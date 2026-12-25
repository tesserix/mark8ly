package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mark8ly/marketplace-api/internal/audit"
)

// StripeConnectConfig turns on "Connect with Stripe" (Connect Standard over
// OAuth): the seller signs in to their own Stripe account and approves, and
// Mark8ly then calls Stripe with PlatformKey on that account. No application
// fee is ever taken.
type StripeConnectConfig struct {
	ClientID    string // ca_…
	PlatformKey string // the platform's secret or restricted key
	StateKey    []byte // signs the OAuth state (connectStateKey(session key))
	RedirectURL string // https://admin.<base>/payments/stripe/callback
	OAuthBase   string // https://connect.stripe.com; tests point it elsewhere
	APIBase     string // https://api.stripe.com; tests point it elsewhere
}

const (
	stripeOAuthBase = "https://connect.stripe.com"
	stripeAPIBase   = "https://api.stripe.com"
)

// WithStripeConnect enables Stripe Connect. Empty ClientID or PlatformKey
// leaves it off (the routes answer connect_unavailable).
func (h *PaymentSettingsHandler) WithStripeConnect(c StripeConnectConfig) *PaymentSettingsHandler {
	if c.OAuthBase == "" {
		c.OAuthBase = stripeOAuthBase
	}
	if c.APIBase == "" {
		c.APIBase = stripeAPIBase
	}
	h.connect = c
	return h
}

func (h *PaymentSettingsHandler) connectEnabled() bool {
	return h.connect.ClientID != "" && h.connect.PlatformKey != "" && len(h.connect.StateKey) > 0 && h.connect.RedirectURL != ""
}

// StartStripeConnect handles POST /settings/stripe-connect: returns the Stripe
// URL the seller is sent to.
func (h *PaymentSettingsHandler) StartStripeConnect(c *gin.Context) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	if !h.connectEnabled() {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "connect_unavailable", "message": "Connecting with Stripe isn't available yet. Paste your Stripe key instead."})
		return
	}
	if !h.stripeOffered(c.Request.Context(), store.CountryCode) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "validation_failed", "message": "Stripe is not offered for stores in " + store.CountryCode + "."})
		return
	}
	state := signConnectState(h.connect.StateKey, connectState{StoreID: store.ID, TenantID: store.TenantID, UserID: c.GetString("user_id"), Slug: store.Slug}, time.Now())
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {h.connect.ClientID},
		"scope":         {"read_write"},
		"state":         {state},
		"redirect_uri":  {h.connect.RedirectURL},
		// Without this Stripe opens a new account in the platform's country.
		"stripe_user[country]": {store.CountryCode},
	}
	c.JSON(http.StatusOK, gin.H{"url": h.connect.OAuthBase + "/oauth/authorize?" + q.Encode()})
}

type completeConnectRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

// CompleteStripeConnect handles POST /settings/stripe-connect/complete with
// the code and state Stripe sent back to the callback.
func (h *PaymentSettingsHandler) CompleteStripeConnect(c *gin.Context) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	if !h.connectEnabled() {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "connect_unavailable", "message": "Connecting with Stripe isn't available yet."})
		return
	}
	var req completeConnectRequest
	_ = c.ShouldBindJSON(&req)
	st, err := verifyConnectState(h.connect.StateKey, req.State, time.Now())
	if err != nil || st.StoreID != store.ID || st.TenantID != store.TenantID || req.Code == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid_state", "message": "This Stripe link has expired. Start again from Settings → Payments."})
		return
	}
	accountID, live, err := h.exchangeStripeCode(c.Request.Context(), req.Code)
	if err != nil {
		h.logger.Warn("stripe connect: token exchange failed", "store_id", store.ID, "err", err)
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "connect_failed", "message": "Stripe didn't connect. Try again, or contact us if it keeps failing."})
		return
	}
	mode := "test"
	if live {
		mode = "live"
	}
	cfg, err := h.saveConnectedAccount(c.Request.Context(), store.ID, store.TenantID, accountID, mode)
	switch {
	case errors.Is(err, errAccountInUse):
		// The exchange already granted access; hand it back rather than keep
		// access to an account no store records.
		h.deauthorize(c.Request.Context(), store.ID, accountID)
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "account_in_use", "message": "That Stripe account is already connected to another store."})
		return
	case err != nil:
		h.logger.Error("stripe connect: save", "store_id", store.ID, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "failed to save payment configuration"})
		return
	}

	h.audit.Emit(c, audit.Event{
		Action:       "payment_provider.updated",
		ResourceType: "payment_provider",
		ResourceID:   "stripe",
		Severity:     audit.SeverityWarning,
		Metadata:     map[string]any{"provider": "stripe", "connection": "connect", "mode": mode},
	})
	h.alertOwner(c, "A Stripe account was connected")
	c.JSON(http.StatusOK, gin.H{"data": h.toPaymentResponse(c.Request.Context(), cfg)})
}

// DisconnectStripe handles DELETE /settings/stripe-connect: tells Stripe to
// revoke Mark8ly's access, then removes the store's Stripe row.
func (h *PaymentSettingsHandler) DisconnectStripe(c *gin.Context) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	var cfg PaymentGatewayConfig
	res := h.db.WithContext(c.Request.Context()).Where("store_id = ? AND provider = 'stripe' AND stripe_account_id IS NOT NULL", store.ID).Limit(1).Find(&cfg)
	if res.Error != nil || res.RowsAffected == 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not_found", "message": "Stripe is not connected."})
		return
	}
	// Best effort: a seller who already revoked access in Stripe still disconnects here.
	h.deauthorize(c.Request.Context(), store.ID, *cfg.StripeAccountID)
	if err := h.db.WithContext(c.Request.Context()).Delete(&PaymentGatewayConfig{}, "id = ?", cfg.ID).Error; err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "failed to disconnect Stripe"})
		return
	}
	h.audit.Emit(c, audit.Event{
		Action:       "payment_provider.removed",
		ResourceType: "payment_provider",
		ResourceID:   "stripe",
		Severity:     audit.SeverityWarning,
		Metadata:     map[string]any{"provider": "stripe", "connection": "connect"},
	})
	h.alertOwner(c, "Stripe was disconnected")
	c.Status(http.StatusNoContent)
}

// deauthorize revokes Mark8ly's access to a connected account. Best effort.
func (h *PaymentSettingsHandler) deauthorize(ctx context.Context, storeID, accountID string) {
	if !h.connectEnabled() {
		return
	}
	if err := h.stripeOAuthPost(ctx, "/oauth/deauthorize", url.Values{
		"client_id": {h.connect.ClientID}, "stripe_user_id": {accountID},
	}, nil); err != nil {
		h.logger.Warn("stripe connect: deauthorize", "store_id", storeID, "err", err)
	}
}

func (h *PaymentSettingsHandler) stripeOffered(ctx context.Context, countryCode string) bool {
	sc, err := h.countryRepo.GetByCode(ctx, countryCode)
	return err == nil && containsProvider(sc.PaymentProviders, "stripe")
}

func (h *PaymentSettingsHandler) exchangeStripeCode(ctx context.Context, code string) (accountID string, live bool, err error) {
	var out struct {
		StripeUserID string `json:"stripe_user_id"`
		Livemode     bool   `json:"livemode"`
	}
	if err := h.stripeOAuthPost(ctx, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}}, &out); err != nil {
		return "", false, err
	}
	if !strings.HasPrefix(out.StripeUserID, "acct_") {
		return "", false, fmt.Errorf("stripe connect: no account id in token response")
	}
	return out.StripeUserID, out.Livemode, nil
}

func (h *PaymentSettingsHandler) stripeOAuthPost(ctx context.Context, path string, form url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.connect.OAuthBase+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(h.connect.PlatformKey, "")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("stripe connect %s: status %d", path, resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

var errAccountInUse = errors.New("stripe connect: account already connected to another store")

// saveConnectedAccount makes the store's Stripe row a Connect row. Keys from a
// previous key connection are cleared in the same write and destroyed after,
// so a failed connection never touches them.
func (h *PaymentSettingsHandler) saveConnectedAccount(ctx context.Context, storeID, tenantID, accountID, mode string) (PaymentGatewayConfig, error) {
	var other int64
	h.db.WithContext(ctx).Model(&PaymentGatewayConfig{}).Where("stripe_account_id = ? AND store_id <> ?", accountID, storeID).Count(&other)
	if other > 0 {
		return PaymentGatewayConfig{}, errAccountInUse
	}
	var existing PaymentGatewayConfig
	res := h.db.WithContext(ctx).Where("store_id = ? AND provider = 'stripe'", storeID).Limit(1).Find(&existing)
	if res.Error != nil {
		return PaymentGatewayConfig{}, res.Error
	}
	acct := accountID
	if res.RowsAffected == 0 {
		cfg := PaymentGatewayConfig{
			TenantID: uuid.MustParse(tenantID), StoreID: uuid.MustParse(storeID), Provider: "stripe",
			StripeAccountID: &acct, Mode: mode, IsActive: true,
		}
		err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&cfg).Error; err != nil {
				return err
			}
			return h.notices.write(ctx, tx, cfg.TenantID, cfg.StoreID, "Stripe", true, true)
		})
		return cfg, asAccountInUse(err)
	}
	// shortcut: a key seller's per-store Stripe webhook endpoint (registered
	// with the old key) stays in their Stripe account after switching; Connect
	// events reach the platform endpoint instead. Delete it with the old key
	// here if sellers report duplicate events.
	oldRefs := []string{existing.APIKeyEncrypted, existing.SecretKeyEncrypted, existing.WebhookSecretEncrypted}
	var cfg PaymentGatewayConfig
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updated := tx.Model(&PaymentGatewayConfig{}).Where("id = ? AND updated_at = ?", existing.ID, existing.UpdatedAt).Updates(map[string]any{
			"stripe_account_id": acct, "api_key_encrypted": "", "secret_key_encrypted": "", "webhook_secret_encrypted": "",
			"mode": mode, "is_active": true, "updated_at": time.Now(),
		})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.First(&cfg, "id=?", existing.ID).Error; err != nil {
			return err
		}
		return h.notices.write(ctx, tx, cfg.TenantID, cfg.StoreID, "Stripe", true, true)
	})
	if err != nil {
		return PaymentGatewayConfig{}, asAccountInUse(err)
	}
	if h.secretStore != nil {
		for _, ref := range oldRefs {
			if ref == "" {
				continue
			}
			if err := h.secretStore.Destroy(ctx, ref); err != nil {
				h.logger.Warn("stripe connect: destroy old key", "store_id", storeID, "err", err)
			}
		}
	}
	return cfg, nil
}

// asAccountInUse maps a lost race on the unique stripe_account_id index to
// errAccountInUse, so a concurrent connect gets the same answer as the check.
func asAccountInUse(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "payment_gateway_configs_stripe_account_uniq" {
		return errAccountInUse
	}
	return err
}

// testStripeConnect asks Stripe whether Mark8ly can still act on the store's
// connected account (GET /v1/account as that account).
func (h *PaymentSettingsHandler) testStripeConnect(ctx context.Context, accountID string) testConnectionResponse {
	if !h.connectEnabled() {
		return testConnectionResponse{Error: "One-click Stripe isn't available right now. Try again later."}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.connect.APIBase+"/v1/account", nil)
	if err != nil {
		return testConnectionResponse{Error: "Couldn't reach Stripe. Try again in a minute."}
	}
	req.SetBasicAuth(h.connect.PlatformKey, "")
	req.Header.Set("Stripe-Account", accountID)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return testConnectionResponse{Error: "Couldn't reach Stripe. Try again in a minute."}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode/100 == 2:
		var account struct {
			ID      string `json:"id"`
			Charges bool   `json:"charges_enabled"`
			Payouts bool   `json:"payouts_enabled"`
		}
		if json.NewDecoder(resp.Body).Decode(&account) != nil || account.ID != accountID {
			return testConnectionResponse{Error: "Stripe did not confirm this account. Check the connected business."}
		}
		if !account.Charges || !account.Payouts {
			return testConnectionResponse{Error: "Stripe has not enabled both payments and payouts. Complete the outstanding requirements in your Stripe Dashboard."}
		}
		return testConnectionResponse{Success: true}
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return testConnectionResponse{Error: "Mark8ly no longer has access to this Stripe account. Reconnect Stripe."}
	default:
		return testConnectionResponse{Error: "Couldn't reach Stripe. Try again in a minute."}
	}
}
