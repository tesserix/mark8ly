package admin

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/internal/payment"
)

// SquareConnectConfig turns on "Connect with Square": the seller signs in to
// Square and approves Mark8ly, which then calls Square with that seller's
// OAuth token. No application fee is taken.
type SquareConnectConfig struct {
	OAuth    payment.SquareOAuth // platform app; BaseURL defaults from the app id
	StateKey []byte              // signs the OAuth state (ConnectStateKey)
}

// squareRenewAfter follows Square's advice to renew tokens every 7 days or
// less (they expire after 30).
const squareRenewAfter = 7 * 24 * time.Hour

// Seller-facing copy for Connect with Square.
const (
	msgSquareUnavailable = "Connecting with Square isn't available yet."
	msgSquareFailed      = "Square didn't connect. Try again, or contact us if it keeps failing."
	msgSquareExpired     = "This Square link has expired. Start again from Settings → Payments."
)

// WithSquareConnect enables Connect with Square. An empty app id or secret
// leaves it off (the routes answer connect_unavailable).
func (h *PaymentSettingsHandler) WithSquareConnect(c SquareConnectConfig) *PaymentSettingsHandler {
	if c.OAuth.BaseURL == "" {
		c.OAuth.BaseURL = payment.SquareBaseURL(payment.SquareModeForApp(c.OAuth.AppID))
	}
	h.square = c
	return h
}

func (h *PaymentSettingsHandler) squareEnabled() bool {
	return h.square.OAuth.AppID != "" && h.square.OAuth.AppSecret != "" && len(h.square.StateKey) > 0
}

func (h *PaymentSettingsHandler) squareMode() string {
	return payment.SquareModeForApp(h.square.OAuth.AppID)
}

// squareGateway talks to Square as the seller, on the platform app's host.
func (h *PaymentSettingsHandler) squareGateway(token string) *payment.SquareGateway {
	return payment.NewSquareGateway(token, h.squareMode()).WithBaseURL(h.square.OAuth.BaseURL)
}

// StartSquareConnect handles POST /settings/square-connect: returns the Square
// URL the seller is sent to.
func (h *PaymentSettingsHandler) StartSquareConnect(c *gin.Context) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	if !h.squareEnabled() {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "connect_unavailable", "message": msgSquareUnavailable})
		return
	}
	sc, err := h.countryRepo.GetByCode(c.Request.Context(), store.CountryCode)
	if err != nil || !containsProvider(sc.PaymentProviders, "square") {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "validation_failed", "message": "Square is not offered for stores in " + store.CountryCode + "."})
		return
	}
	state := signConnectState(h.square.StateKey, connectState{StoreID: store.ID, TenantID: store.TenantID, UserID: c.GetString("user_id"), Slug: store.Slug}, time.Now())
	c.JSON(http.StatusOK, gin.H{"url": h.square.OAuth.AuthorizeURL(state)})
}

// CompleteSquareConnect handles POST /settings/square-connect/complete with
// the code and state Square sent back to the callback.
func (h *PaymentSettingsHandler) CompleteSquareConnect(c *gin.Context) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	if !h.squareEnabled() {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "connect_unavailable", "message": msgSquareUnavailable})
		return
	}
	var req completeConnectRequest
	_ = c.ShouldBindJSON(&req)
	st, err := verifyConnectState(h.square.StateKey, req.State, time.Now())
	if err != nil || st.StoreID != store.ID || st.TenantID != store.TenantID || req.Code == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid_state", "message": msgSquareExpired})
		return
	}
	ctx := c.Request.Context()
	tokens, err := h.square.OAuth.ExchangeCode(ctx, req.Code)
	if err != nil {
		h.logger.Warn("square connect: token exchange failed", "store_id", store.ID, "err", err)
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "connect_failed", "message": msgSquareFailed})
		return
	}
	// Checkout charges at the main location, in its currency only.
	loc, err := h.squareGateway(tokens.AccessToken).MainLocation(ctx)
	if err != nil {
		h.revokeUnusedSquare(ctx, store.ID, tokens.MerchantID)
		h.logger.Warn("square connect: location check failed", "store_id", store.ID, "err", err)
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "connect_failed", "message": msgSquareFailed})
		return
	}
	if !strings.EqualFold(loc.Currency, store.CurrencyCode) || !loc.CanCharge || loc.Status != "ACTIVE" {
		h.revokeUnusedSquare(ctx, store.ID, tokens.MerchantID)
		msg := "Your main Square location charges in " + loc.Currency + ", but this store sells in " + store.CurrencyCode + ". Connect a Square account whose main location is in the store's country."
		if strings.EqualFold(loc.Currency, store.CurrencyCode) {
			msg = "Square can't take card payments at your main location yet. Finish setting up payments in Square, then connect again."
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "location_unusable", "message": msg})
		return
	}
	cfg, err := h.saveSquareAccount(ctx, store.ID, store.TenantID, tokens)
	switch {
	case errors.Is(err, errSquareAccountInUse):
		// No revoke: Square revokes by merchant, which would cut off the store using it.
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "account_in_use", "message": "That Square account is already connected to another store."})
		return
	case err != nil:
		h.logger.Error("square connect: save", "store_id", store.ID, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "failed to save payment configuration"})
		return
	}
	h.audit.Emit(c, audit.Event{
		Action:       "payment_provider.updated",
		ResourceType: "payment_provider",
		ResourceID:   "square",
		Severity:     audit.SeverityWarning,
		Metadata:     map[string]any{"provider": "square", "connection": "connect", "mode": cfg.Mode},
	})
	h.alertOwner(c, "A Square account was connected")
	c.JSON(http.StatusOK, gin.H{"data": h.toPaymentResponse(ctx, cfg)})
}

// DisconnectSquare handles DELETE /settings/square-connect: revokes Mark8ly's
// access in Square, then removes the store's Square row and its tokens.
func (h *PaymentSettingsHandler) DisconnectSquare(c *gin.Context) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	ctx := c.Request.Context()
	var cfg PaymentGatewayConfig
	res := h.db.WithContext(ctx).Where("store_id = ? AND tenant_id = ? AND provider = 'square'", store.ID, store.TenantID).Limit(1).Find(&cfg)
	if res.Error != nil || res.RowsAffected == 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not_found", "message": "Square is not connected."})
		return
	}
	// Best effort: a seller who already removed Mark8ly in Square still disconnects here.
	if cfg.SquareMerchantID != nil {
		h.revokeSquare(ctx, store.ID, *cfg.SquareMerchantID)
	}
	if err := h.db.WithContext(ctx).Delete(&PaymentGatewayConfig{}, "id = ?", cfg.ID).Error; err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "failed to disconnect Square"})
		return
	}
	h.destroyRefs(ctx, store.ID, cfg.APIKeyEncrypted, cfg.SecretKeyEncrypted, cfg.WebhookSecretEncrypted)
	h.audit.Emit(c, audit.Event{
		Action:       "payment_provider.removed",
		ResourceType: "payment_provider",
		ResourceID:   "square",
		Severity:     audit.SeverityWarning,
		Metadata:     map[string]any{"provider": "square", "connection": "connect"},
	})
	h.alertOwner(c, "Square was disconnected")
	c.Status(http.StatusNoContent)
}

// RefreshSquareTokens renews the access token of every connected Square store
// not renewed in 7 days. A seller who removed Mark8ly in Square has Square
// switched off and the owner told. Other failures are logged at Error on every
// run, so an alert fires long before the 30-day expiry. Returns how many renewed.
func (h *PaymentSettingsHandler) RefreshSquareTokens(ctx context.Context, limit int) (int, error) {
	if !h.squareEnabled() {
		return 0, nil
	}
	var rows []PaymentGatewayConfig
	if err := h.db.WithContext(ctx).
		Where("provider = 'square' AND is_active AND square_merchant_id IS NOT NULL AND (token_refreshed_at IS NULL OR token_refreshed_at < ?)", time.Now().Add(-squareRenewAfter)).
		Order("token_refreshed_at NULLS FIRST").Limit(limit).Find(&rows).Error; err != nil {
		return 0, err
	}
	renewed := 0
	for _, row := range rows {
		if err := h.refreshSquareRow(ctx, row); err != nil {
			h.logger.Error("square token renewal failed", "store_id", row.StoreID.String(), "err", err)
			continue
		}
		renewed++
	}
	return renewed, nil
}

func (h *PaymentSettingsHandler) refreshSquareRow(ctx context.Context, row PaymentGatewayConfig) error {
	refresh, err := h.resolveCredential(ctx, row.SecretKeyEncrypted)
	if err != nil {
		return err
	}
	tokens, err := h.square.OAuth.Refresh(ctx, refresh)
	if errors.Is(err, payment.ErrSquareAccessRevoked) {
		if err := h.db.WithContext(ctx).Model(&PaymentGatewayConfig{}).Where("id = ?", row.ID).Update("is_active", false).Error; err != nil {
			return err
		}
		h.logger.Warn("square access revoked; square switched off", "store_id", row.StoreID.String())
		h.alertStoreOwner(ctx, row.StoreID.String(), row.TenantID.String(), "Square stopped taking payments: Mark8ly's access was removed in Square. Reconnect Square in Settings → Payments.", "")
		return nil
	}
	if err != nil {
		return err
	}
	tenant, store := row.TenantID.String(), row.StoreID.String()
	accessRef, err := h.putCredential(ctx, tenant, "square", squareSlot("access_token", store), tokens.AccessToken)
	if err != nil {
		return err
	}
	refreshRef := row.SecretKeyEncrypted
	if tokens.RefreshToken != "" && tokens.RefreshToken != refresh {
		if refreshRef, err = h.putCredential(ctx, tenant, "square", squareSlot("refresh_token", store), tokens.RefreshToken); err != nil {
			h.destroyRefs(ctx, store, accessRef)
			return err
		}
	}
	now := time.Now()
	res := h.db.WithContext(ctx).Model(&PaymentGatewayConfig{}).
		Where("id = ? AND api_key_encrypted = ? AND square_merchant_id = ?", row.ID, row.APIKeyEncrypted, derefStringPtr(row.SquareMerchantID)).
		Updates(map[string]any{"api_key_encrypted": accessRef, "secret_key_encrypted": refreshRef, "token_refreshed_at": now, "updated_at": now})
	if res.Error != nil || res.RowsAffected != 1 {
		// Lost to a reconnect or disconnect: keep theirs, drop what we wrote.
		h.destroyReplaced(ctx, store, [][2]string{{accessRef, ""}, {refreshRef, row.SecretKeyEncrypted}})
		if res.Error != nil {
			return res.Error
		}
		return errors.New("square token renewal: row changed during renewal")
	}
	h.destroyReplaced(ctx, store, [][2]string{{row.APIKeyEncrypted, accessRef}, {row.SecretKeyEncrypted, refreshRef}})
	return nil
}

// testSquare asks Square whether Mark8ly can still act for the store.
func (h *PaymentSettingsHandler) testSquare(ctx context.Context, cfg PaymentGatewayConfig) testConnectionResponse {
	if !h.squareEnabled() {
		return testConnectionResponse{Error: "Connect with Square isn't available right now. Try again later."}
	}
	token, err := h.resolveCredential(ctx, cfg.APIKeyEncrypted)
	if err != nil || token == "" {
		return testConnectionResponse{Error: "Reconnect Square: its access is missing."}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	loc, err := h.squareGateway(token).MainLocation(ctx)
	switch {
	case errors.Is(err, payment.ErrKeysRejected):
		return testConnectionResponse{Error: "Mark8ly no longer has access to this Square account. Reconnect Square."}
	case err != nil:
		return testConnectionResponse{Error: "Couldn't reach Square. Try again in a minute."}
	case !loc.CanCharge || loc.Status != "ACTIVE":
		return testConnectionResponse{Error: "Square can't take card payments at your main location. Check your Square account."}
	}
	return testConnectionResponse{Success: true}
}

var errSquareAccountInUse = errors.New("square connect: account already connected to another store")

// saveSquareAccount makes the store's Square row hold the new tokens. Old
// tokens are destroyed only after the row points at the new ones.
func (h *PaymentSettingsHandler) saveSquareAccount(ctx context.Context, storeID, tenantID string, t *payment.SquareTokens) (PaymentGatewayConfig, error) {
	var other int64
	h.db.WithContext(ctx).Model(&PaymentGatewayConfig{}).Where("square_merchant_id = ? AND store_id <> ?", t.MerchantID, storeID).Count(&other)
	if other > 0 {
		return PaymentGatewayConfig{}, errSquareAccountInUse
	}
	var existing PaymentGatewayConfig
	res := h.db.WithContext(ctx).Where("store_id = ? AND provider = 'square'", storeID).Limit(1).Find(&existing)
	if res.Error != nil {
		return PaymentGatewayConfig{}, res.Error
	}
	accessRef, err := h.putCredential(ctx, tenantID, "square", squareSlot("access_token", storeID), t.AccessToken)
	if err != nil {
		return PaymentGatewayConfig{}, err
	}
	refreshRef, err := h.putCredential(ctx, tenantID, "square", squareSlot("refresh_token", storeID), t.RefreshToken)
	if err != nil {
		h.destroyRefs(ctx, storeID, accessRef)
		return PaymentGatewayConfig{}, err
	}
	merchant, now := t.MerchantID, time.Now()
	var cfg PaymentGatewayConfig
	err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if res.RowsAffected == 0 {
			cfg = PaymentGatewayConfig{
				TenantID: uuid.MustParse(tenantID), StoreID: uuid.MustParse(storeID), Provider: "square",
				APIKeyEncrypted: accessRef, SecretKeyEncrypted: refreshRef, SquareMerchantID: &merchant,
				TokenRefreshedAt: &now, Mode: h.squareMode(), IsActive: true,
			}
			if err := tx.Create(&cfg).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Model(&PaymentGatewayConfig{}).Where("id = ?", existing.ID).Updates(map[string]any{
				"api_key_encrypted": accessRef, "secret_key_encrypted": refreshRef, "webhook_secret_encrypted": "",
				"square_merchant_id": merchant, "token_refreshed_at": now, "mode": h.squareMode(), "is_active": true, "updated_at": now,
			}).Error; err != nil {
				return err
			}
			if err := tx.First(&cfg, "id = ?", existing.ID).Error; err != nil {
				return err
			}
		}
		return h.notices.write(ctx, tx, cfg.TenantID, cfg.StoreID, "Square", true, true)
	})
	if err != nil {
		h.destroyRefs(ctx, storeID, accessRef, refreshRef)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "payment_gateway_configs_square_merchant_uniq" {
			return PaymentGatewayConfig{}, errSquareAccountInUse
		}
		return PaymentGatewayConfig{}, err
	}
	if res.RowsAffected > 0 {
		h.destroyReplaced(ctx, storeID, [][2]string{
			{existing.APIKeyEncrypted, accessRef}, {existing.SecretKeyEncrypted, refreshRef}, {existing.WebhookSecretEncrypted, ""},
		})
	}
	return cfg, nil
}

// revokeUnusedSquare hands back a grant no store uses. Square revokes every
// token for the merchant, so a merchant any store holds is left alone.
func (h *PaymentSettingsHandler) revokeUnusedSquare(ctx context.Context, storeID, merchantID string) {
	var held int64
	if err := h.db.WithContext(ctx).Model(&PaymentGatewayConfig{}).Where("square_merchant_id = ?", merchantID).Count(&held).Error; err != nil || held > 0 {
		return
	}
	h.revokeSquare(ctx, storeID, merchantID)
}

// revokeSquare removes Mark8ly's access to a Square account. Best effort.
func (h *PaymentSettingsHandler) revokeSquare(ctx context.Context, storeID, merchantID string) {
	if !h.squareEnabled() || merchantID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := h.square.OAuth.Revoke(ctx, merchantID); err != nil {
		h.logger.Warn("square connect: revoke", "store_id", storeID, "err", err)
	}
}

// squareSlot names a new secret for each token write. Slots are otherwise per
// tenant and overwritten in place; a fresh one per write means a write that
// loses a race, or a connect that fails, never touches the tokens in use, and
// the row's reference changes on every write, so a compare-and-swap on it works.
func squareSlot(field, storeID string) string {
	return field + "_" + storeID + "_" + uuid.NewString()[:8]
}

// destroyReplaced deletes each old reference that the row no longer uses. A
// store may hand back the same reference for a rewritten slot; that one stays.
func (h *PaymentSettingsHandler) destroyReplaced(ctx context.Context, storeID string, pairs [][2]string) {
	for _, p := range pairs {
		if p[0] != p[1] {
			h.destroyRefs(ctx, storeID, p[0])
		}
	}
}

// destroyRefs deletes stored secrets by reference. Best effort: a leftover
// secret is unreachable once no row points at it.
func (h *PaymentSettingsHandler) destroyRefs(ctx context.Context, storeID string, refs ...string) {
	if h.secretStore == nil {
		return
	}
	for _, ref := range refs {
		if ref == "" {
			continue
		}
		if err := h.secretStore.Destroy(ctx, ref); err != nil {
			h.logger.Warn("destroy payment secret", "store_id", storeID, "err", err)
		}
	}
}
