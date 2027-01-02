// Package admin — settings.go: admin handlers for payment, shipping, and tax
// configuration. Each handler operates on per-store config tables created in
// migration 000008 and validates providers against supported_countries.
package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/contactinfo"
	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/payment"
	"github.com/mark8ly/marketplace-api/internal/payment/stripewebhook"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/shippingconnect"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
	"github.com/mark8ly/marketplace-api/pkg/bgwork"
)

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

// maskKey returns "****" + last 4 chars for display. Returns "****" when the
// input is too short to safely reveal a suffix.
//
// NOTE: callers that hold a ciphertext (api_key_encrypted /
// secret_key_encrypted columns) must pass the *plaintext* here, not the
// ciphertext — the whole point of the mask is to let the merchant
// recognize their own key. Use maskEncryptedKey below when you only
// have the ciphertext + an Encryptor.
func maskKey(key string) string {
	if len(key) <= 4 {
		return "****"
	}
	return "****" + key[len(key)-4:]
}

// maskEncryptedKey decrypts a stored ciphertext and returns the masked
// plaintext tail. On decrypt failure (key rotated, malformed ciphertext,
// noop→aes drift) we fall back to a neutral "****" — never leak any part
// of the raw ciphertext into the response, since the merchant will
// interpret it as their real key and report a false recognition match.
func maskEncryptedKey(enc crypto.Encryptor, ciphertext string) string {
	if ciphertext == "" {
		return ""
	}
	if enc == nil {
		return "****"
	}
	plaintext, err := enc.Decrypt(ciphertext)
	if err != nil || plaintext == "" {
		return "****"
	}
	return maskKey(plaintext)
}

// maskStoredKey resolves a carriersecrets Store reference (either
// "gsm://..." or a legacy inline ciphertext) back to plaintext and
// returns the masked tail. Fall back to a neutral "****" on any
// resolution failure — missing IAM, transient GCP error, malformed
// ref — so we never leak a reference string into the admin UI where
// the merchant would treat it as their real key.
func maskStoredKey(ctx context.Context, store carriersecrets.Store, reference string) string {
	if reference == "" {
		return ""
	}
	if store == nil {
		return "****"
	}
	plaintext, err := store.Get(ctx, reference)
	if err != nil || plaintext == "" {
		return "****"
	}
	return maskKey(plaintext)
}

// storeFromCtx extracts the *stores.Store set by the StoreMiddleware. Returns
// nil and writes a 401 if the store is absent.
func storeFromCtx(c *gin.Context) *stores.Store {
	v, ok := c.Get("store")
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"error":   "unauthorized",
			"message": "missing store context",
		})
		return nil
	}
	s, _ := v.(*stores.Store)
	if s == nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"error":   "unauthorized",
			"message": "missing store context",
		})
		return nil
	}
	return s
}

// credentialStore checks the authenticated store again at the credential boundary.
// Never take tenant or store ownership from a settings payload.
func credentialStore(c *gin.Context) *stores.Store {
	store := storeFromCtx(c)
	if store == nil {
		return nil
	}
	tenantID, tenantErr := uuid.Parse(store.TenantID)
	storeID, storeErr := uuid.Parse(store.ID)
	if tenantErr != nil || storeErr != nil || tenantID == uuid.Nil || storeID == uuid.Nil ||
		c.GetString("tenant_id") != store.TenantID || c.Param("storeId") != store.ID {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "invalid_store_scope", "message": "Select your store and sign in again."})
		return nil
	}
	return store
}

// containsProvider returns true if haystack contains needle (case-insensitive).
func containsProvider(haystack []string, needle string) bool {
	lower := strings.ToLower(needle)
	for _, p := range haystack {
		if strings.ToLower(p) == lower {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// GORM model: payment_gateway_configs
// ---------------------------------------------------------------------------

// PaymentGatewayConfig is the GORM model for the payment_gateway_configs table.
//
// WebhookSecretEncrypted is separate from SecretKeyEncrypted (spec §2.6):
// providers like Razorpay used to share one string between the API secret
// and the webhook-signature secret, letting a compromised API key forge
// signed webhooks. When NULL, webhook verification falls back to
// SecretKeyEncrypted for legacy merchants who have not yet split creds.
type PaymentGatewayConfig struct {
	ID                     uuid.UUID `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()"`
	TenantID               uuid.UUID `gorm:"column:tenant_id;type:uuid;not null"`
	StoreID                uuid.UUID `gorm:"column:store_id;type:uuid;not null"`
	Provider               string    `gorm:"column:provider;type:varchar(20);not null"`
	APIKeyEncrypted        string    `gorm:"column:api_key_encrypted;type:text;not null"`
	SecretKeyEncrypted     string    `gorm:"column:secret_key_encrypted;type:text"`
	WebhookSecretEncrypted string    `gorm:"column:webhook_secret_encrypted;type:text"`
	// StripeAccountID is the seller's connected Stripe account (Connect);
	// such a row has no keys of its own.
	StripeAccountID *string `gorm:"column:stripe_account_id;type:varchar(64)"`
	// SquareMerchantID is the seller's Square account (Connect with Square);
	// the row keeps that seller's OAuth access and refresh tokens as its keys.
	SquareMerchantID *string    `gorm:"column:square_merchant_id;type:varchar(64)"`
	TokenRefreshedAt *time.Time `gorm:"column:token_refreshed_at"`
	Mode             string     `gorm:"column:mode;type:varchar(10);not null;default:test"`
	IsActive         bool       `gorm:"column:is_active;type:boolean;not null;default:false"`
	CreatedAt        time.Time  `gorm:"column:created_at;not null;default:now()"`
	UpdatedAt        time.Time  `gorm:"column:updated_at;not null;default:now()"`
}

func (PaymentGatewayConfig) TableName() string { return "payment_gateway_configs" }

// ---------------------------------------------------------------------------
// PaymentSettingsHandler
// ---------------------------------------------------------------------------

// PaymentSettingsHandler provides CRUD for per-store payment gateway configs.
type PaymentSettingsHandler struct {
	notices     setupNotifications
	db          *gorm.DB
	countryRepo country.Repository
	audit       *audit.Emitter // optional — nil-safe
	encryptor   crypto.Encryptor
	// secretStore, when non-nil, short-circuits the Encryptor-based
	// write path and persists per-tenant credentials to GCP Secret
	// Manager (HybridStore) or an inline fallback (InlineStore). Nil
	// keeps legacy Encryptor-only behaviour so `make dev` and older
	// deployments remain buildable.
	secretStore carriersecrets.Store
	logger      *slog.Logger
	// When wired, require the destination and its signing secret before saving.
	webhookProvisioner *stripewebhook.Provisioner
	publicAPIBase      string
	// razorpayBaseURL overrides Razorpay's API host for the key check (tests).
	razorpayBaseURL string
	paypalBaseURL   string
	// connect configures Stripe Connect (stripe_connect.go); zero is off.
	connect StripeConnectConfig
	// square configures Connect with Square (square_connect.go); zero is off.
	square SquareConnectConfig
	// ownerMail and adminURL back alertOwner (payment_owner_alert.go).
	ownerMail email.Client
	adminURL  string
}

// WithRazorpayBaseURL points the Razorpay key check at another host (tests).
func (h *PaymentSettingsHandler) WithRazorpayBaseURL(u string) *PaymentSettingsHandler {
	h.razorpayBaseURL = u
	return h
}

// WithPayPalBaseURL points the PayPal key check at another host (tests).
func (h *PaymentSettingsHandler) WithPayPalBaseURL(u string) *PaymentSettingsHandler {
	h.paypalBaseURL = u
	return h
}

// Seller-facing copy for the PayPal key check.
const (
	msgPayPalRejected    = "PayPal rejected this client ID and secret. Check you copied them from the app for the mode you chose (sandbox or live)."
	msgPayPalUnavailable = "We couldn't reach PayPal to check your keys. Nothing was saved. Try again in a minute."
)

// Seller-facing copy for the Razorpay key check.
const (
	msgRazorpayRejected    = "Razorpay rejected these keys. Generate new keys in Razorpay and save them here."
	msgRazorpayUnavailable = "We couldn't reach Razorpay to check your keys. Nothing was saved. Try again in a minute."
)

// checkRazorpayKeys asks Razorpay whether the key pair works.
func (h *PaymentSettingsHandler) checkRazorpayKeys(ctx context.Context, keyID, keySecret, mode string) error {
	g := payment.NewRazorpayGateway(keyID, keySecret, mode)
	if h.razorpayBaseURL != "" {
		g = g.WithBaseURL(h.razorpayBaseURL)
	}
	return g.CheckKeys(ctx)
}

// storedRazorpayKeys returns the store's saved Razorpay Key ID and secret;
// found is false when Razorpay was never saved.
func (h *PaymentSettingsHandler) storedRazorpayKeys(ctx context.Context, tenantID, storeID string) (keyID, secret string, found bool, err error) {
	var cfg PaymentGatewayConfig
	res := h.db.WithContext(ctx).Where("tenant_id = ? AND store_id = ? AND provider = ?", tenantID, storeID, "razorpay").Limit(1).Find(&cfg)
	if res.Error != nil || res.RowsAffected == 0 {
		return "", "", false, res.Error
	}
	if keyID, err = h.resolveCredential(ctx, cfg.APIKeyEncrypted); err != nil {
		return "", "", true, err
	}
	if secret, err = h.resolveCredential(ctx, cfg.SecretKeyEncrypted); err != nil {
		return "", "", true, err
	}
	return keyID, secret, true, nil
}

// resolveCredential reads a stored key back from its reference.
func (h *PaymentSettingsHandler) resolveCredential(ctx context.Context, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	if h.secretStore != nil {
		return h.secretStore.Get(ctx, ref)
	}
	return h.encryptor.Decrypt(ref)
}

// WithStripeWebhookProvisioner enables automatic webhook registration.
func (h *PaymentSettingsHandler) WithStripeWebhookProvisioner(
	p *stripewebhook.Provisioner, publicAPIBase string,
) *PaymentSettingsHandler {
	h.webhookProvisioner = p
	h.publicAPIBase = publicAPIBase
	return h
}

// NewPaymentSettingsHandler constructs a PaymentSettingsHandler.
func NewPaymentSettingsHandler(db *gorm.DB, countryRepo country.Repository, enc crypto.Encryptor, logger *slog.Logger) *PaymentSettingsHandler {
	return &PaymentSettingsHandler{db: db, countryRepo: countryRepo, encryptor: enc, logger: logger}
}

// WithSecretStore wires a carriersecrets.Store so PaymentSettings
// writes go to GCP Secret Manager (HybridStore) instead of returning
// an inline ciphertext. Chainable.
func (h *PaymentSettingsHandler) WithSecretStore(s carriersecrets.Store) *PaymentSettingsHandler {
	h.secretStore = s
	return h
}

// WithAudit attaches an audit emitter so payment provider changes land
// in Settings -> Audit Logs. Nil-safe.
func (h *PaymentSettingsHandler) WithAudit(e *audit.Emitter) *PaymentSettingsHandler {
	h.audit = e
	return h
}

// paymentConfigResponse is the safe wire DTO with keys masked.
type paymentConfigResponse struct {
	ID            string `json:"id"`
	Provider      string `json:"provider"`
	APIKey        string `json:"api_key"`
	SecretKey     string `json:"secret_key"`
	WebhookSecret string `json:"webhook_secret"` // masked; empty when not configured
	// Connection is "connect" for a Stripe account connected by OAuth, else "keys".
	Connection string `json:"connection"`
	// StripeAccountID is the connected account (acct_…); not secret.
	StripeAccountID string `json:"stripe_account_id,omitempty"`
	// SquareMerchantID is the connected Square account; not secret.
	SquareMerchantID string `json:"square_merchant_id,omitempty"`
	Mode             string `json:"mode"`
	IsActive         bool   `json:"is_active"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// toPaymentResponse serializes a row for the wire. When the handler
// has a secretStore wired, mask resolution goes through it (so
// gsm:// references and legacy ciphertext both work); otherwise we
// fall back to the Encryptor-based masker.
func (h *PaymentSettingsHandler) toPaymentResponse(ctx context.Context, cfg PaymentGatewayConfig) paymentConfigResponse {
	return paymentConfigResponse{
		ID:               cfg.ID.String(),
		Provider:         cfg.Provider,
		APIKey:           h.maskKeyField(ctx, cfg.APIKeyEncrypted),
		SecretKey:        h.maskKeyField(ctx, cfg.SecretKeyEncrypted),
		WebhookSecret:    h.maskKeyField(ctx, cfg.WebhookSecretEncrypted),
		Connection:       connectionOf(cfg),
		StripeAccountID:  derefStringPtr(cfg.StripeAccountID),
		SquareMerchantID: derefStringPtr(cfg.SquareMerchantID),
		Mode:             cfg.Mode,
		IsActive:         cfg.IsActive,
		CreatedAt:        cfg.CreatedAt.Format(time.RFC3339),
		UpdatedAt:        cfg.UpdatedAt.Format(time.RFC3339),
	}
}

// maskKeyField resolves a ref/ciphertext through the wired store or
// encryptor. Keeps the two surfaces in one place so a future field
// addition (webhook_secret etc.) doesn't forget either path.
func (h *PaymentSettingsHandler) maskKeyField(ctx context.Context, ref string) string {
	if strings.HasPrefix(ref, "ssm://") {
		return "Stored securely"
	}
	if h.secretStore != nil {
		return maskStoredKey(ctx, h.secretStore, ref)
	}
	return maskEncryptedKey(h.encryptor, ref)
}

// List handles GET /settings/payments — returns all payment configs for the store.
func (h *PaymentSettingsHandler) List(c *gin.Context) {
	store := credentialStore(c)
	if store == nil {
		return
	}

	var configs []PaymentGatewayConfig
	err := h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ?", store.TenantID, store.ID).
		Order("provider ASC").
		Find(&configs).Error
	if err != nil {
		h.logger.Error("list payment configs", "store_id", store.ID, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to list payment configurations",
		})
		return
	}

	resp := make([]paymentConfigResponse, 0, len(configs))
	for _, cfg := range configs {
		resp = append(resp, h.toPaymentResponse(c.Request.Context(), cfg))
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// paymentUpsertRequest is the request body for PUT /settings/payments/:provider.
// WebhookSecret is optional; when omitted (nil) the existing value is
// preserved, so UI forms don't have to re-submit webhook secrets on
// every save. An explicit empty string clears the column.
type paymentUpsertRequest struct {
	APIKey        string  `json:"api_key"    binding:"required"`
	SecretKey     string  `json:"secret_key"`
	WebhookSecret *string `json:"webhook_secret"`
	Mode          string  `json:"mode"       binding:"required,oneof=test live"`
	IsActive      bool    `json:"is_active"`
}

// Upsert handles PUT /settings/payments/:provider — create or update a payment
// gateway config. Validates the provider is supported for the store's country.
func (h *PaymentSettingsHandler) Upsert(c *gin.Context) {
	store := credentialStore(c)
	if store == nil {
		return
	}
	provider := strings.ToLower(c.Param("provider"))
	if provider == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "provider is required",
		})
		return
	}

	var req paymentUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": err.Error(),
		})
		return
	}

	// Validate provider is supported for the store's country.
	supported, err := h.countryRepo.GetByCode(c.Request.Context(), store.CountryCode)
	if err != nil {
		h.logger.Error("lookup country for provider validation", "country", store.CountryCode, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to validate provider",
		})
		return
	}
	if !containsProvider(supported.PaymentProviders, provider) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "provider " + provider + " is not supported for country " + store.CountryCode,
		})
		return
	}

	if provider == "square" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "validation_failed", "message": "Square is connected by signing in to Square. Use Connect with Square on the Square card."})
		return
	}

	if store, ok := h.secretStore.(interface {
		StripeTarget() carriersecrets.CredentialTarget
	}); provider == "stripe" && ok {
		target := store.StripeTarget()
		req.APIKey = strings.TrimSpace(req.APIKey)
		if req.Mode != target.Mode() || !shippingconnect.ValidStripeValue(target, "api_key", req.APIKey) || req.SecretKey != "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid_key", "field": "api_key", "message": "Use a restricted or secret Stripe " + target.Mode() + " key in " + target.Mode() + " mode. Leave the separate secret key empty."})
			return
		}
		if req.WebhookSecret != nil && *req.WebhookSecret != "" && !shippingconnect.ValidStripeValue(target, "webhook_secret", *req.WebhookSecret) {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid_key", "field": "webhook_secret", "message": "Enter the destination signing secret beginning with whsec_."})
			return
		}
	}

	// Razorpay keys are checked before anything is stored. The Key ID and its
	// mode always; the secret only when one was sent (blank keeps the stored one).
	if provider == "razorpay" {
		id, secret, err := payment.ValidateRazorpayKeys(req.APIKey, req.SecretKey, req.Mode)
		var ke *payment.KeyError
		if errors.As(err, &ke) {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid_key", "field": ke.Field, "message": ke.Message})
			return
		}
		req.APIKey, req.SecretKey = id, secret
		// A blank secret keeps the stored one. The pair to prove is then the
		// sent Key ID with the stored secret, unless the Key ID is unchanged.
		checkSecret := req.SecretKey
		if checkSecret == "" {
			storedID, storedSecret, found, err := h.storedRazorpayKeys(c.Request.Context(), store.TenantID, store.ID)
			if err != nil {
				h.logger.Error("read stored razorpay keys", "store_id", store.ID, "err", err)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "failed to save payment configuration"})
				return
			}
			if !found || storedSecret == "" {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid_key", "field": "secret_key", "message": "Paste the Key Secret from Razorpay."})
				return
			}
			if storedID != req.APIKey {
				checkSecret = storedSecret
			}
		}
		// New keys are proved with Razorpay before they are stored.
		if checkSecret != "" {
			switch err := h.checkRazorpayKeys(c.Request.Context(), req.APIKey, checkSecret, req.Mode); {
			case errors.Is(err, payment.ErrKeysRejected):
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "keys_rejected", "message": msgRazorpayRejected})
				return
			case err != nil:
				c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": "provider_unavailable", "message": msgRazorpayUnavailable})
				return
			}
		}
	}

	// New PayPal keys are proved with PayPal before they are stored. A blank
	// secret keeps the stored pair, which was checked when it was saved.
	if provider == "paypal" && req.APIKey != "" && req.SecretKey != "" {
		gw, err := payment.NewGateway(provider, req.APIKey, req.SecretKey, req.Mode)
		if err == nil {
			pg := gw.(*payment.PayPalGateway)
			if h.paypalBaseURL != "" {
				pg.WithBaseURL(h.paypalBaseURL)
			}
			err = pg.CheckKeys(c.Request.Context())
		}
		switch {
		case errors.Is(err, payment.ErrKeysRejected):
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "keys_rejected", "message": msgPayPalRejected})
			return
		case err != nil:
			c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": "provider_unavailable", "message": msgPayPalUnavailable})
			return
		}
	}

	storeUUID, _ := uuid.Parse(store.ID)
	tenantUUID, _ := uuid.Parse(store.TenantID)

	if provider == "stripe" {
		defer func() {
			if c.Writer.Status() >= 400 {
				h.notices.failed(c.Request.Context(), h.db, tenantUUID, storeUUID, "Stripe")
			}
		}()
	}
	credentialContext := func(field string) context.Context {
		return carriersecrets.ForStripe(c.Request.Context(), provider, store.TenantID, store.ID, req.Mode, field)
	}
	apiKeyEnc, err := h.putCredential(credentialContext("api_key"), store.TenantID, provider, "api_key", req.APIKey)
	if err != nil {
		h.logger.Error("persist payment api_key", "store_id", store.ID, "provider", provider, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to secure payment configuration",
		})
		return
	}
	var secretKeyEnc string
	if req.SecretKey != "" {
		secretKeyEnc, err = h.putCredential(credentialContext("secret_key"), store.TenantID, provider, "secret_key", req.SecretKey)
		if err != nil {
			h.logger.Error("persist payment secret_key", "store_id", store.ID, "provider", provider, "err", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error":   "internal",
				"message": "failed to secure payment configuration",
			})
			return
		}
	}

	// Webhook secret uses a pointer so we can distinguish "not sent"
	// (preserve existing) from "sent empty" (clear the column).
	var webhookSecretEnc string
	webhookTouched := req.WebhookSecret != nil
	if webhookTouched && *req.WebhookSecret != "" {
		webhookSecretEnc, err = h.putCredential(credentialContext("webhook_secret"), store.TenantID, provider, "webhook_secret", *req.WebhookSecret)
		if err != nil {
			h.logger.Error("persist payment webhook_secret", "store_id", store.ID, "provider", provider, "err", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error":   "internal",
				"message": "failed to secure payment configuration",
			})
			return
		}
	}

	cfg := PaymentGatewayConfig{
		TenantID:               tenantUUID,
		StoreID:                storeUUID,
		Provider:               provider,
		APIKeyEncrypted:        apiKeyEnc,
		SecretKeyEncrypted:     secretKeyEnc,
		WebhookSecretEncrypted: webhookSecretEnc,
		Mode:                   req.Mode,
		IsActive:               req.IsActive,
	}

	var previous PaymentGatewayConfig
	result := h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, provider).
		First(&previous)

	// Commit both references together. Never activate an incomplete connection
	// or displace a working one when Stripe or secure storage fails.
	webhookStatus := ""
	if provider == "stripe" && h.webhookProvisioner != nil && (result.Error == nil || errors.Is(result.Error, gorm.ErrRecordNotFound)) {
		if h.publicAPIBase == "" {
			c.AbortWithStatusJSON(503, gin.H{"error": "webhook_unavailable", "message": "Stripe webhook setup is unavailable. Contact support."})
			return
		}
		haveSecret := webhookSecretEnc != "" || (!webhookTouched && previous.Mode == req.Mode && previous.WebhookSecretEncrypted != "")
		endpoint := stripewebhook.EndpointURL(h.publicAPIBase, store.Slug)
		res, err := h.webhookProvisioner.Ensure(c.Request.Context(), provisioningSecretFor(provider, req), endpoint, haveSecret, nil)
		if errors.Is(err, stripewebhook.ErrMissingSigningSecret) {
			c.AbortWithStatusJSON(409, gin.H{"error": "webhook_secret_required", "message": "This Stripe destination already exists. Enter its webhook signing secret and save again."})
			return
		}
		if err != nil {
			c.AbortWithStatusJSON(502, gin.H{"error": "webhook_setup_failed", "message": "Stripe setup was not saved. Check the API key, webhook permissions and destination events."})
			return
		}
		if res.Secret != "" {
			webhookSecretEnc, err = h.putCredential(credentialContext("webhook_secret"), store.TenantID, provider, "webhook_secret", res.Secret)
			if err != nil {
				c.AbortWithStatusJSON(502, gin.H{"error": "webhook_storage_failed", "message": "Stripe created a destination but Mark8ly could not secure the signing secret. Use the existing destination’s signing secret when retrying."})
				return
			}
			cfg.WebhookSecretEncrypted = webhookSecretEnc
			webhookTouched = true
		}
		webhookStatus = string(res.Action)
	}
	ctx := c.Request.Context()
	err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			cfg.ID = uuid.New()
			if err := tx.Create(&cfg).Error; err != nil {
				return err
			}
		} else if result.Error != nil {
			return result.Error
		} else {
			updates := map[string]any{
				"api_key_encrypted": apiKeyEnc,
				"mode":              req.Mode,
				"is_active":         req.IsActive,
				"updated_at":        time.Now(),
			}
			// A blank secret means "keep the stored one" (the form says so).
			if req.SecretKey != "" {
				updates["secret_key_encrypted"] = secretKeyEnc
			}
			// Saving keys switches a Stripe store from Connect back to keys.
			if provider == "stripe" {
				updates["stripe_account_id"] = nil
			}
			if webhookTouched {
				// Only write when the caller explicitly sent the field;
				// omitted → preserve existing encrypted value.
				updates["webhook_secret_encrypted"] = webhookSecretEnc
			}
			// Another save may have completed during external provisioning.
			// Never pair its signing secret with a stale set of keys.
			changed := tx.Model(&PaymentGatewayConfig{}).Where("id=? AND tenant_id=? AND store_id=? AND provider=? AND updated_at=?", previous.ID, tenantUUID, storeUUID, provider, previous.UpdatedAt).Updates(updates)
			if changed.Error != nil {
				return changed.Error
			}
			if changed.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
			if err := tx.First(&cfg, "id=? AND tenant_id=? AND store_id=? AND provider=?", previous.ID, tenantUUID, storeUUID, provider).Error; err != nil {
				return err
			}
		}
		if provider == "stripe" {
			return h.notices.write(ctx, tx, tenantUUID, storeUUID, "Stripe", cfg.IsActive, true)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "configuration_changed", "message": "Payment settings changed. Refresh before saving again."})
			return
		}
		h.logger.Error("save payment configuration failed", "store_id", store.ID, "provider", provider)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "Failed to save payment configuration."})
		return
	}

	h.audit.Emit(c, audit.Event{
		Action:       "payment_provider.updated",
		ResourceType: "payment_provider",
		ResourceID:   provider,
		Severity:     audit.SeverityWarning,
		Metadata: map[string]any{
			"provider":       provider,
			"mode":           req.Mode,
			"connection":     "keys",
			"webhook_status": webhookStatus,
			"is_active":      req.IsActive,
		},
	})
	h.alertOwner(c, paymentProviderName(provider)+" settings were saved")
	resp := gin.H{"data": h.toPaymentResponse(c.Request.Context(), cfg)}
	if webhookStatus != "" {
		resp["webhook_status"] = webhookStatus
	}
	c.JSON(http.StatusOK, resp)
}

// provisioningSecretFor returns the plaintext key that can call Stripe's
// management API, or "" when the request did not carry one.
//
// The subtlety this exists to pin: **Stripe's sk_… lives in api_key, not
// secret_key.** Stripe has only one non-webhook secret, so
// PaymentConfigForm relabels the API key field "Secret API key" and hides
// the Secret key field entirely (see its comment). Reading req.SecretKey
// for Stripe therefore always yields "" — webhook provisioning would
// silently never run for the one provider it is written for, and nothing
// would look broken.
//
// Other providers genuinely have a separate Key + Secret, but none of them
// provisions webhooks today, so they return "" rather than guessing.
func provisioningSecretFor(provider string, req paymentUpsertRequest) string {
	if strings.ToLower(provider) != "stripe" {
		return ""
	}
	return strings.TrimSpace(req.APIKey)
}

// putCredential routes a plaintext credential through the wired Store,
// falling back to the envelope encryptor when no store is configured.
// Returns the opaque reference the caller persists to
// api_key_encrypted / secret_key_encrypted.
func (h *PaymentSettingsHandler) putCredential(ctx context.Context, tenantID, provider, field, plaintext string) (string, error) {
	if h.secretStore != nil {
		return h.secretStore.Put(ctx, carriersecrets.Scope{
			TenantID: tenantID,
			Domain:   "payment",
			Provider: provider,
			Field:    field,
		}, plaintext)
	}
	return h.encryptor.Encrypt(plaintext)
}

// Delete handles DELETE /settings/payments/:provider — removes the config row.
func (h *PaymentSettingsHandler) Delete(c *gin.Context) {
	store := credentialStore(c)
	if store == nil {
		return
	}
	provider := strings.ToLower(c.Param("provider"))
	if provider == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "provider is required",
		})
		return
	}

	storeUUID, _ := uuid.Parse(store.ID)
	// Load existing row first so we can destroy the detached GCP SM
	// secrets after the DB row is dropped. Lookup failure falls
	// through to the Delete below — the 404 path is still correct.
	var existing PaymentGatewayConfig
	_ = h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, provider).
		First(&existing).Error
	res := h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, provider).
		Delete(&PaymentGatewayConfig{})
	if res.Error != nil {
		h.logger.Error("delete payment config", "store_id", store.ID, "provider", provider, "err", res.Error)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to delete payment configuration",
		})
		return
	}
	if res.RowsAffected == 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
			"error":   "not_found",
			"message": "payment configuration not found for provider " + provider,
		})
		return
	}

	// Destroy the underlying GCP SM secrets (no-op when the column
	// held an inline ciphertext). Errors only log — the DB row is
	// already gone and the merchant action succeeded.
	if h.secretStore != nil {
		if err := h.secretStore.Destroy(c.Request.Context(), existing.APIKeyEncrypted); err != nil {
			h.logger.Warn("destroy payment api_key secret", "store_id", store.ID, "provider", provider, "err", err)
		}
		if err := h.secretStore.Destroy(c.Request.Context(), existing.SecretKeyEncrypted); err != nil {
			h.logger.Warn("destroy payment secret_key secret", "store_id", store.ID, "provider", provider, "err", err)
		}
		if err := h.secretStore.Destroy(c.Request.Context(), existing.WebhookSecretEncrypted); err != nil {
			h.logger.Warn("destroy payment webhook_secret secret", "store_id", store.ID, "provider", provider, "err", err)
		}
	}

	h.audit.Emit(c, audit.Event{
		Action:       "payment_provider.removed",
		ResourceType: "payment_provider",
		ResourceID:   provider,
		Severity:     audit.SeverityWarning,
		Metadata:     map[string]any{"provider": provider},
	})
	h.alertOwner(c, paymentProviderName(provider)+" was removed")
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"deleted": true}})
}

// testConnectionResponse is the wire DTO for POST /settings/payments/:provider/test.
type testConnectionResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// TestConnection handles POST /settings/payments/:provider/test — verifies
// stored credentials by attempting a zero-value auth call.
func (h *PaymentSettingsHandler) TestConnection(c *gin.Context) {
	store := credentialStore(c)
	if store == nil {
		return
	}
	provider := strings.ToLower(c.Param("provider"))
	if provider == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "provider is required",
		})
		return
	}

	storeUUID, _ := uuid.Parse(store.ID)
	var cfg PaymentGatewayConfig
	err := h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, provider).
		First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
			"error":   "not_found",
			"message": "payment configuration not found for provider " + provider,
		})
		return
	}
	if err != nil {
		h.logger.Error("lookup payment config for test", "store_id", store.ID, "provider", provider, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to retrieve payment configuration",
		})
		return
	}

	if provider == "razorpay" {
		c.JSON(http.StatusOK, gin.H{"data": h.testRazorpay(c.Request.Context(), cfg)})
		return
	}

	if provider == "square" {
		c.JSON(http.StatusOK, gin.H{"data": h.testSquare(c.Request.Context(), cfg)})
		return
	}

	if provider == "stripe" && connectionOf(cfg) == "connect" {
		c.JSON(http.StatusOK, gin.H{"data": h.testStripeConnect(c.Request.Context(), *cfg.StripeAccountID)})
		return
	}

	if provider == "stripe" && h.webhookProvisioner != nil {
		result := testConnectionResponse{Error: "Check the saved Stripe key, webhook signing secret, destination status and subscribed events."}
		resolve := func(field, ref string) (string, error) {
			return h.resolveCredential(carriersecrets.ForStripe(c.Request.Context(), provider, store.TenantID, store.ID, cfg.Mode, field), ref)
		}
		key, keyErr := resolve("api_key", cfg.APIKeyEncrypted)
		signing, signErr := resolve("webhook_secret", cfg.WebhookSecretEncrypted)
		if keyErr == nil && signErr == nil && strings.HasPrefix(signing, "whsec_") && h.publicAPIBase != "" && h.webhookProvisioner.Verify(c.Request.Context(), key, stripewebhook.EndpointURL(h.publicAPIBase, store.Slug)) == nil {
			result = testConnectionResponse{Success: true}
		}
		c.JSON(http.StatusOK, gin.H{"data": result})
		return
	}

	// Other providers: only checks a key is stored.
	resp := testConnectionResponse{Success: true}
	if cfg.APIKeyEncrypted == "" {
		resp = testConnectionResponse{
			Success: false,
			Error:   "api_key is empty",
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// ---------------------------------------------------------------------------
// ShippingSettingsHandler
// ---------------------------------------------------------------------------

// ShippingSettingsHandler provides CRUD for per-store shipping carrier configs.
// It delegates to the shipping.Repository for actual DB ops since that repo
// already has full carrier-config CRUD.
type ShippingSettingsHandler struct {
	verifyShiprocket  func(context.Context, string, string, shipping.Address) error
	stationTarget     carriersecrets.CredentialTarget
	notices           setupNotifications
	stationSetup      stationAccount
	stationConnector  shippingconnect.Connector
	manualDelivery    bool
	shippitConnector  shippingconnect.Connector
	shippitStoreID    string
	shippitSandbox    *shipping.ShippitSandboxCatalog
	easyshipTransport http.RoundTripper
	shippitTransport  http.RoundTripper
	managed           *shipping.ManagedCatalog
	db                *gorm.DB
	countryRepo       country.Repository
	encryptor         crypto.Encryptor
	secretStore       carriersecrets.Store
	logger            *slog.Logger
	// warehouseRepo upserts the store-level warehouse row (#177, the cheap
	// half) alongside the legacy warehouse_* columns below. Stateless, so
	// constructing it here rather than threading it through every caller
	// of NewShippingSettingsHandler costs nothing.
	warehouseRepo *warehouse.Repository
}

// NewShippingSettingsHandler constructs a ShippingSettingsHandler.
func NewShippingSettingsHandler(db *gorm.DB, countryRepo country.Repository, enc crypto.Encryptor, logger *slog.Logger) *ShippingSettingsHandler {
	return &ShippingSettingsHandler{db: db, countryRepo: countryRepo, encryptor: enc, logger: logger, warehouseRepo: warehouse.NewRepository()}
}

// WithSecretStore wires a carriersecrets.Store so carrier credential
// writes go to GCP Secret Manager when available. Chainable.
func (h *ShippingSettingsHandler) WithSecretStore(s carriersecrets.Store) *ShippingSettingsHandler {
	h.secretStore = s
	return h
}

// putCredential is the shipping-side equivalent of the payment handler's
// helper: Store when wired, Encryptor otherwise.
func (h *ShippingSettingsHandler) putCredential(ctx context.Context, tenantID, provider, field, plaintext string) (string, error) {
	if h.secretStore != nil {
		return h.secretStore.Put(ctx, carriersecrets.Scope{
			TenantID: tenantID,
			Domain:   "shipping",
			Provider: provider,
			Field:    field,
		}, plaintext)
	}
	return h.encryptor.Encrypt(plaintext)
}

// maskKeyField resolves a ref/ciphertext through the wired store or
// encryptor.
func (h *ShippingSettingsHandler) maskKeyField(ctx context.Context, ref string) string {
	if strings.HasPrefix(ref, "ssm://") || strings.HasPrefix(ref, "simulation://") {
		return "Platform managed"
	}
	if h.secretStore != nil {
		return maskStoredKey(ctx, h.secretStore, ref)
	}
	return maskEncryptedKey(h.encryptor, ref)
}

// shippingConfigResponse is the safe wire DTO for carrier configs.
type shippingConfigResponse struct {
	Station               *shipping.ShipStationSetup `json:"shipstation,omitempty"`
	Simulation            bool                       `json:"simulation"`
	Ownership             string                     `json:"ownership"`
	ID                    string                     `json:"id"`
	Provider              string                     `json:"provider"`
	APIKey                string                     `json:"api_key"`
	SecretKey             string                     `json:"secret_key"`
	Mode                  string                     `json:"mode"`
	Enabled               bool                       `json:"enabled"`
	HandlingFee           string                     `json:"handling_fee"`
	FreeShippingThreshold string                     `json:"free_shipping_threshold"`
	// Fallback weight for products that carry none. 500 unless the
	// merchant changes it — see migration 000120.
	DefaultParcelWeightGrams int `json:"default_parcel_weight_grams"`
	// WarehouseID is which warehouse this carrier ships from. The
	// warehouse_* fields below are that warehouse's address, resolved for
	// display; the id is what the admin's picker binds to (#177 PR 5d).
	WarehouseID            string `json:"warehouse_id,omitempty"`
	WarehouseName          string `json:"warehouse_name,omitempty"`
	WarehouseLine1         string `json:"warehouse_line1,omitempty"`
	WarehouseLine2         string `json:"warehouse_line2,omitempty"`
	WarehouseCity          string `json:"warehouse_city,omitempty"`
	WarehouseRegion        string `json:"warehouse_region,omitempty"`
	WarehousePostal        string `json:"warehouse_postal,omitempty"`
	WarehouseCountry       string `json:"warehouse_country,omitempty"`
	WarehousePhone         string `json:"warehouse_phone,omitempty"`
	WarehouseContactPerson string `json:"warehouse_contact_person,omitempty"`
	WarehouseEmail         string `json:"warehouse_email,omitempty"`
	// Pickup automation — surfaced so the admin UI can render the
	// "Auto-schedule Delhivery pickup" checkbox + slot selector and
	// preserve the merchant's choice across saves.
	AutoSchedulePickup     bool   `json:"auto_schedule_pickup"`
	DefaultPickupSlotStart string `json:"default_pickup_slot_start,omitempty"`
	DefaultPickupSlotEnd   string `json:"default_pickup_slot_end,omitempty"`
	CreatedAt              string `json:"created_at"`
	UpdatedAt              string `json:"updated_at"`
}

// ShippingCarrierConfigRow matches the shipping_carrier_configs table with all
// columns including warehouse fields. The shipping.CarrierConfig model is
// already available but we define a local view to cover all DB columns.
type ShippingCarrierConfigRow struct {
	ID                 uuid.UUID `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()"`
	TenantID           uuid.UUID `gorm:"column:tenant_id;type:uuid;not null"`
	StoreID            uuid.UUID `gorm:"column:store_id;type:uuid;not null"`
	Provider           string    `gorm:"column:provider;type:varchar(20);not null"`
	APIKeyEncrypted    string    `gorm:"column:api_key_encrypted;type:text;not null"`
	SecretKeyEncrypted string    `gorm:"column:secret_key_encrypted;type:text"`
	Mode               string    `gorm:"column:mode;type:varchar(10);not null;default:test"`
	IsActive           bool      `gorm:"column:is_active;type:boolean;not null;default:false"`
	// WarehouseID points at the store-level warehouses row (migration
	// 000095, #177). Nullable: a config saved with a blank warehouse name
	// never gets one, and the FK is ON DELETE SET NULL. *uuid.UUID rather
	// than uuid.UUID so GORM writes SQL NULL instead of the zero UUID.
	//
	// #484 dropped the WarehouseName/Line1/Line2/City/Region/Postal/
	// Country/Phone fields that used to mirror this row's legacy
	// warehouse_* columns: they are no longer read anywhere (see
	// toShippingResponse and resolveWarehouseForSync), which is what
	// makes dropping those columns in a later migration safe.
	WarehouseID              *uuid.UUID      `gorm:"column:warehouse_id;type:uuid"`
	HandlingFee              decimal.Decimal `gorm:"column:handling_fee;type:numeric(12,2);not null;default:0"`
	FreeShippingMin          decimal.Decimal `gorm:"column:free_shipping_min;type:numeric(12,2)"`
	DefaultParcelWeightGrams int             `gorm:"column:default_parcel_weight_grams;not null;default:500"`
	// Pickup automation. See shipping.CarrierConfig for the rationale.
	AutoSchedulePickup     bool      `gorm:"column:auto_schedule_pickup;type:boolean;not null;default:false"`
	DefaultPickupSlotStart string    `gorm:"column:default_pickup_slot_start;type:varchar(8);default:14:00:00"`
	DefaultPickupSlotEnd   string    `gorm:"column:default_pickup_slot_end;type:varchar(8);default:18:00:00"`
	CreatedAt              time.Time `gorm:"column:created_at;not null;default:now()"`
	UpdatedAt              time.Time `gorm:"column:updated_at;not null;default:now()"`
}

func (ShippingCarrierConfigRow) TableName() string { return "shipping_carrier_configs" }

func (h *ShippingSettingsHandler) toShippingResponse(ctx context.Context, cfg ShippingCarrierConfigRow) shippingConfigResponse {
	// #484 removed the legacy warehouse_* columns as a read source: every
	// warehouse_* field on the wire response (the JSON shape is kept
	// unchanged for the admin frontend — see PR description) now comes
	// from the warehouses row via cfg.WarehouseID, or stays blank when
	// there isn't one. A missing/unresolvable warehouse just means blank
	// values, not a failed response — same behaviour a blank legacy
	// address used to produce.
	var wh warehouse.Warehouse
	if cfg.WarehouseID != nil {
		resolved, err := h.warehouseRepo.ByID(ctx, h.db, cfg.WarehouseID.String())
		if err == nil {
			wh = resolved
		} else {
			h.logger.Warn("shipping settings response: warehouse_id has no matching row",
				"store_id", cfg.StoreID.String(), "warehouse_id", cfg.WarehouseID.String(), "err", err)
		}
	}
	warehouseID := ""
	if wh.ID != "" {
		warehouseID = wh.ID
	}
	ownership := "merchant"
	if shipping.IsManagedProvider(cfg.Provider) {
		ownership = "platform"
	}
	return shippingConfigResponse{
		Ownership:  ownership,
		Simulation: shipping.IsSimulatedProvider(cfg.Provider),
		ID:         cfg.ID.String(),
		Provider:   cfg.Provider,
		APIKey: func() string {
			if cfg.Provider == "easyship" || cfg.Provider == "shippit" || cfg.Provider == "shipengine" {
				return "Stored securely"
			}
			return h.maskKeyField(ctx, cfg.APIKeyEncrypted)
		}(),
		SecretKey:                h.maskKeyField(ctx, cfg.SecretKeyEncrypted),
		Mode:                     cfg.Mode,
		Enabled:                  cfg.IsActive,
		HandlingFee:              cfg.HandlingFee.String(),
		FreeShippingThreshold:    cfg.FreeShippingMin.String(),
		DefaultParcelWeightGrams: cfg.DefaultParcelWeightGrams,
		WarehouseID:              warehouseID,
		WarehouseName:            wh.Name,
		WarehouseLine1:           wh.Line1,
		WarehouseLine2:           wh.Line2,
		WarehouseCity:            wh.City,
		WarehouseRegion:          wh.Region,
		WarehousePostal:          wh.PostalCode,
		WarehouseCountry:         wh.CountryCode,
		WarehousePhone:           wh.Phone,
		WarehouseContactPerson:   wh.ContactPerson,
		WarehouseEmail:           wh.Email,
		AutoSchedulePickup:       cfg.AutoSchedulePickup,
		DefaultPickupSlotStart:   cfg.DefaultPickupSlotStart,
		DefaultPickupSlotEnd:     cfg.DefaultPickupSlotEnd,
		CreatedAt:                cfg.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                cfg.UpdatedAt.Format(time.RFC3339),
	}
}

// List handles GET /settings/shipping — returns all shipping carrier configs.
func (h *ShippingSettingsHandler) List(c *gin.Context) {
	if h.manualDelivery {
		if storeFromCtx(c) == nil {
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": []shippingConfigResponse{}})
		return
	}
	store := credentialStore(c)
	if store == nil {
		return
	}

	var configs []ShippingCarrierConfigRow
	err := h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ?", store.TenantID, store.ID).
		Order("provider ASC").
		Find(&configs).Error
	if err != nil {
		h.logger.Error("list shipping configs", "store_id", store.ID, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to list shipping configurations",
		})
		return
	}

	resp := make([]shippingConfigResponse, 0, len(configs))
	for _, cfg := range configs {
		if cfg.Provider == "shiprocket" {
			if h.managed.ShiprocketPilotEnabled() && store.CountryCode == "IN" && store.CurrencyCode == "INR" {
				resp = append(resp, shippingConfigResponse{ID: cfg.ID.String(), Provider: cfg.Provider, Ownership: "merchant", Mode: cfg.Mode, APIKey: "Stored securely", SecretKey: "Stored securely"})
			}
			continue
		}
		resp = append(resp, h.toShippingResponse(c.Request.Context(), cfg))
	}

	managed, err := h.managed.Configs(c.Request.Context(), h.db, store.ID)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "managed_shipping_unavailable", "message": "Could not load Mark8ly shipping."})
		return
	}
	for _, cfg := range managed {
		resp = append(resp, h.toShippingResponse(c.Request.Context(), ShippingCarrierConfigRow{
			ID: cfg.ID, StoreID: cfg.StoreID, TenantID: cfg.TenantID, Provider: cfg.Provider, APIKeyEncrypted: cfg.APIKey,
			SecretKeyEncrypted: cfg.SecretKey, Mode: cfg.Mode, IsActive: cfg.Enabled, WarehouseID: cfg.WarehouseID,
			DefaultParcelWeightGrams: cfg.DefaultParcelWeightGrams,
		}))
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// shippingUpsertRequest is the request body for PUT /settings/shipping/:provider.
//
// APIKey and SecretKey are NOT required on update: an admin editing the
// warehouse address or toggling Active on an existing row shouldn't have
// to re-enter their Delhivery token every time. When blank, the handler
// keeps the previously-encrypted value. A blank submit on a new row (no
// existing row) still fails — validated after the lookup below.
type shippingUpsertRequest struct {
	CheckStation     bool    `json:"-"`
	PublishWarehouse bool    `json:"publish_warehouse"`
	APIKey           string  `json:"api_key"`
	SecretKey        string  `json:"secret_key"`
	Mode             string  `json:"mode"       binding:"required,oneof=test live"`
	IsActive         bool    `json:"is_active"`
	HandlingFee      float64 `json:"handling_fee"`
	FreeShippingMin  float64 `json:"free_shipping_min"`
	// Optional: 0 or absent keeps whatever the row already has, so an
	// older client cannot silently reset a merchant's chosen weight.
	DefaultParcelWeightGrams int `json:"default_parcel_weight_grams"`
	// WarehouseID binds this carrier to an existing warehouse and is what
	// the admin sends since #177 PR 5d. It takes precedence over the
	// WarehouseName/address fields below, which remain only so a client
	// that has not been updated yet keeps working — the free-text name is
	// the trap this whole issue exists to remove, since a mistyped one
	// created a SECOND, stockless warehouse rather than editing the first.
	WarehouseID            string `json:"warehouse_id"`
	WarehouseName          string `json:"warehouse_name"`
	WarehouseLine1         string `json:"warehouse_line1"`
	WarehouseLine2         string `json:"warehouse_line2"`
	WarehouseCity          string `json:"warehouse_city"`
	WarehouseRegion        string `json:"warehouse_region"`
	WarehousePostal        string `json:"warehouse_postal"`
	WarehouseCountry       string `json:"warehouse_country"`
	WarehousePhone         string `json:"warehouse_phone"`
	WarehouseContactPerson string `json:"warehouse_contact_person"`
	WarehouseEmail         string `json:"warehouse_email"`
	// Pickup automation. AutoSchedulePickup is a *bool so zero-value
	// (JSON omitted) keeps the DB default instead of forcing false
	// on every save — we don't want the checkbox to flip itself off
	// because the admin resaved a row without touching it. Slot
	// fields are plain strings; blank means "keep the stored value".
	AutoSchedulePickup     *bool  `json:"auto_schedule_pickup"`
	DefaultPickupSlotStart string `json:"default_pickup_slot_start"`
	DefaultPickupSlotEnd   string `json:"default_pickup_slot_end"`
}

// blankPreservesExistingWarehouseField resolves what to write for a warehouse
// contact_person/email field on save: a non-blank submitted value always wins: a
// blank one means "the merchant didn't touch this field" and must NOT overwrite a
// previously-saved value, because warehouse.Repository.Upsert's ON CONFLICT clause
// unconditionally overwrites both columns and has no "leave unchanged" mode of its
// own. Every pre-#483 warehouses row has these NULL (migration 000095's backfill
// never set them), so falling through to "" on a genuinely new/untouched warehouse
// is correct too — there is nothing to preserve yet.
func blankPreservesExistingWarehouseField(submitted, existing string) string {
	if v := strings.TrimSpace(submitted); v != "" {
		return v
	}
	return existing
}

// Upsert handles PUT /settings/shipping/:provider — create or update a shipping
// carrier config. Validates the carrier is supported for the store's country.
func (h *ShippingSettingsHandler) Upsert(c *gin.Context) {
	h.configure(c, false)
}

func (h *ShippingSettingsHandler) CheckShipStation(c *gin.Context) {
	h.configure(c, true)
}

func (h *ShippingSettingsHandler) configure(c *gin.Context, checkOnly bool) {
	provider := "shipengine"
	if !checkOnly {
		provider = strings.ToLower(c.Param("provider"))
	}
	if automatedDeliveryDisabled(c, h.manualDelivery) {
		return
	}
	store := credentialStore(c)
	if store == nil {
		return
	}

	if provider == "shiprocket" {
		c.AbortWithStatus(403)
		return
	}
	if provider == "shippit" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "use_shippit_connect", "message": "Use the Shippit connection flow to verify and securely store this account."})
		return
	}

	if shipping.IsManagedProvider(provider) {
		c.JSON(http.StatusForbidden, gin.H{"code": "managed_shipping_read_only", "message": "Mark8ly shipping is managed by the platform and cannot be changed or removed."})
		return
	}

	if provider == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "provider is required",
		})
		return
	}

	if provider == "shipengine" || provider == "easyship" {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	}
	var req shippingUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": err.Error(),
		})
		return
	}

	req.CheckStation = checkOnly
	// warehouse_contact_person is a free-text name — no format validation.
	// warehouse_email only gets checked when non-blank; a blank submit
	// means "leave it unchanged" (see blankPreservesExistingWarehouseField
	// below) and isn't a value to validate at all.
	if v := strings.TrimSpace(req.WarehouseEmail); v != "" {
		if _, err := mail.ParseAddress(v); err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"error":   "validation_failed",
				"message": "warehouse_email is not a valid email address",
			})
			return
		}
	}

	// Validate carrier is supported for the store's country.
	supported, err := h.countryRepo.GetByCode(c.Request.Context(), store.CountryCode)
	if err != nil {
		h.logger.Error("lookup country for carrier validation", "country", store.CountryCode, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to validate carrier",
		})
		return
	}
	if provider != "easyship" && !containsProvider(supported.ShippingCarriers, provider) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "carrier " + provider + " is not supported for country " + store.CountryCode,
		})
		return
	}

	storeUUID, _ := uuid.Parse(store.ID)
	tenantUUID, _ := uuid.Parse(store.TenantID)

	// Look up the existing row first so we can decide whether a blank
	// api_key in the payload means "keep the stored ciphertext" (update
	// path) or "missing required credential" (create path).
	var existing ShippingCarrierConfigRow
	lookup := h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, provider).
		First(&existing)
	isCreate := errors.Is(lookup.Error, gorm.ErrRecordNotFound)
	if lookup.Error != nil && !isCreate {
		h.logger.Error("lookup shipping config", "store_id", store.ID, "provider", provider, "err", lookup.Error)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to save shipping configuration",
		})
		return
	}
	if isCreate && strings.TrimSpace(req.APIKey) == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "api_key is required when creating a new carrier configuration",
		})
		return
	}

	// Persist only when the caller supplied a new credential. Blank =
	// preserve what's already stored. Route through the Store when
	// wired so the DB column holds a gsm:// reference in production.
	apiKeyEnc := existing.APIKeyEncrypted
	var setup *shipping.ShipStationSetup
	if provider == "shipengine" {
		if !checkOnly && !req.CheckStation {
			defer func() {
				if c.Writer.Status() >= 400 {
					h.notices.failed(c.Request.Context(), h.db, tenantUUID, storeUUID, "ShipStation")
				}
			}()
		}
		var proceed bool
		apiKeyEnc, setup, proceed = h.prepareStation(c, store, req, existing)
		if !proceed {
			return
		}
	} else if provider == "easyship" {
		var proceed bool
		apiKeyEnc, proceed = h.prepareEasyship(c, store, req, existing)
		if !proceed {
			return
		}
	} else if strings.TrimSpace(req.APIKey) != "" {
		apiKeyEnc, err = h.putCredential(c.Request.Context(), store.TenantID, provider, "api_key", strings.TrimSpace(req.APIKey))
		if err != nil {
			h.logger.Error("persist shipping api_key", "store_id", store.ID, "provider", provider, "err", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error":   "internal",
				"message": "failed to secure shipping configuration",
			})
			return
		}
	}
	secretKeyEnc := existing.SecretKeyEncrypted
	if strings.TrimSpace(req.SecretKey) != "" {
		secretKeyEnc, err = h.putCredential(c.Request.Context(), store.TenantID, provider, "secret_key", strings.TrimSpace(req.SecretKey))
		if err != nil {
			h.logger.Error("persist shipping secret_key", "store_id", store.ID, "provider", provider, "err", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error":   "internal",
				"message": "failed to secure shipping configuration",
			})
			return
		}
	}

	// Resolve auto-schedule toggle: explicit value > existing value > true
	// default. The DB default covers fresh rows; this covers the edit
	// path where the admin might have turned it off and the checkbox
	// wasn't present in an older version of the form.
	autoSchedule := false // pickup is booked from the order, not with the label
	if !isCreate {
		autoSchedule = existing.AutoSchedulePickup
	}
	if req.AutoSchedulePickup != nil {
		autoSchedule = *req.AutoSchedulePickup
	}
	slotStart := strings.TrimSpace(req.DefaultPickupSlotStart)
	if slotStart == "" && !isCreate {
		slotStart = existing.DefaultPickupSlotStart
	}
	if slotStart == "" {
		slotStart = "14:00:00"
	}
	slotEnd := strings.TrimSpace(req.DefaultPickupSlotEnd)
	if slotEnd == "" && !isCreate {
		slotEnd = existing.DefaultPickupSlotEnd
	}
	if slotEnd == "" {
		slotEnd = "18:00:00"
	}

	// Same checks as the Warehouses page, for callers (the CLI) that still
	// send the address inline instead of a warehouse_id.
	if strings.TrimSpace(req.WarehouseID) == "" && strings.TrimSpace(req.WarehouseName) != "" {
		if !contactinfo.ValidPostalCode(req.WarehouseCountry, req.WarehousePostal) {
			RespondErr(c, apperrors.ValidationFailed("warehouse_postal", "Enter a valid postcode for this country"), h.logger)
			return
		}
		if !contactinfo.ValidPhone(strings.TrimSpace(req.WarehousePhone)) {
			RespondErr(c, apperrors.ValidationFailed("warehouse_phone", "Enter a valid phone number"), h.logger)
			return
		}
	}

	cfg := ShippingCarrierConfigRow{
		TenantID:               tenantUUID,
		StoreID:                storeUUID,
		Provider:               provider,
		APIKeyEncrypted:        apiKeyEnc,
		SecretKeyEncrypted:     secretKeyEnc,
		Mode:                   req.Mode,
		IsActive:               req.IsActive,
		HandlingFee:            decimal.NewFromFloat(req.HandlingFee),
		FreeShippingMin:        decimal.NewFromFloat(req.FreeShippingMin),
		AutoSchedulePickup:     autoSchedule,
		DefaultPickupSlotStart: slotStart,
		DefaultPickupSlotEnd:   slotEnd,
	}

	// The carrier-config write and the warehouse upsert share a transaction:
	// a warehouse created here for a config that then failed to save would
	// be a row nothing references, and warehouse.Repository.Upsert takes a
	// *gorm.DB precisely so it can join a caller's transaction like this one.
	txErr := h.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if provider == "shipengine" {
			if err := h.notices.write(c.Request.Context(), tx, tenantUUID, storeUUID, "ShipStation", req.IsActive, true); err != nil {
				return err
			}
		}
		// A blank name was never a usable warehouse — the migration's own
		// backfill skips those rows too, and Delhivery keys on the name.
		// Leave warehouse_id untouched (nil on create, whatever it already
		// was on update) rather than manufacturing an empty warehouse row.
		if id := strings.TrimSpace(req.WarehouseID); id != "" {
			// The id path does NOT write the warehouse. The address is the
			// warehouse's own, edited on /settings/warehouses; a carrier
			// save that could still rewrite it would put the same address
			// behind two forms, which is how the two drifted apart before.
			wh, err := h.warehouseRepo.LiveForStore(c.Request.Context(), tx, id, store.ID)
			if err != nil {
				return err
			}
			whID, err := uuid.Parse(wh.ID)
			if err != nil {
				return err
			}
			cfg.WarehouseID = &whID
		} else if strings.TrimSpace(req.WarehouseName) != "" {
			// A blank contact_person/email in this save means "the merchant
			// didn't touch this field", not "clear it" — warehouseRepo.Upsert's
			// ON CONFLICT clause overwrites both columns unconditionally, so we
			// resolve what to actually write ourselves before calling it.
			//
			// Resolved by (store_id, name) — the SAME key Upsert conflicts on
			// below — not by existing.WarehouseID. The two can disagree:
			// clearing warehouse_name on a config nils cfg.WarehouseID (see
			// the block below this one) while the underlying warehouses row
			// survives untouched, so a later re-save of the SAME name must
			// still find that row to preserve its contact fields, even though
			// nothing currently points at it by id. A lookup miss (brand new
			// name) or any other error just means nothing to fall back to —
			// log and continue with blanks rather than failing the save.
			existingContactPerson, existingEmail := "", ""
			prior, err := h.warehouseRepo.ByStoreAndName(c.Request.Context(), tx, store.ID, strings.TrimSpace(req.WarehouseName))
			if err == nil {
				existingContactPerson = prior.ContactPerson
				existingEmail = prior.Email
			} else if !errors.Is(err, warehouse.ErrNotFound) {
				h.logger.Warn("shipping settings upsert: warehouse lookup by name failed",
					"store_id", store.ID, "warehouse_name", req.WarehouseName, "err", err)
			}
			wh, err := h.warehouseRepo.Upsert(c.Request.Context(), tx, warehouse.Warehouse{
				TenantID:      store.TenantID,
				StoreID:       store.ID,
				Name:          req.WarehouseName,
				Line1:         req.WarehouseLine1,
				Line2:         req.WarehouseLine2,
				City:          req.WarehouseCity,
				Region:        req.WarehouseRegion,
				PostalCode:    req.WarehousePostal,
				CountryCode:   req.WarehouseCountry,
				Phone:         req.WarehousePhone,
				ContactPerson: blankPreservesExistingWarehouseField(req.WarehouseContactPerson, existingContactPerson),
				Email:         blankPreservesExistingWarehouseField(req.WarehouseEmail, existingEmail),
			})
			if err != nil {
				return err
			}
			whID, err := uuid.Parse(wh.ID)
			if err != nil {
				return err
			}
			cfg.WarehouseID = &whID
		}

		if isCreate {
			cfg.ID = uuid.New()
			return tx.Create(&cfg).Error
		}

		updates := map[string]any{
			"api_key_encrypted":         apiKeyEnc,
			"secret_key_encrypted":      secretKeyEnc,
			"mode":                      req.Mode,
			"is_active":                 req.IsActive,
			"handling_fee":              decimal.NewFromFloat(req.HandlingFee),
			"free_shipping_min":         decimal.NewFromFloat(req.FreeShippingMin),
			"auto_schedule_pickup":      autoSchedule,
			"default_pickup_slot_start": slotStart,
			"default_pickup_slot_end":   slotEnd,
			"updated_at":                time.Now(),
		}
		// Only written when supplied. A 0 (absent in JSON) leaves the
		// existing value alone, so an older admin build cannot silently
		// reset a merchant's chosen parcel weight back to the default.
		if req.DefaultParcelWeightGrams > 0 {
			updates["default_parcel_weight_grams"] = req.DefaultParcelWeightGrams
		}
		// #484: the legacy warehouse_* columns are no longer written here.
		// warehouse_id is still updated on every save, including when it's
		// cleared (a blank warehouse_name leaves cfg.WarehouseID nil — see
		// above): this map is a full overwrite, so a merchant clearing
		// warehouse_name today must still clear the pickup address.
		//
		// This only clears THIS config's pointer. The warehouses row is
		// untouched and other carriers for the store keep their own
		// warehouse_id, so nothing is orphaned by it.
		updates["warehouse_id"] = cfg.WarehouseID
		if err := tx.Model(&ShippingCarrierConfigRow{}).
			Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, provider).
			Updates(updates).Error; err != nil {
			return err
		}
		return tx.Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, provider).First(&cfg).Error
	})
	if txErr != nil {
		// A warehouse_id naming nothing this store can ship from is the
		// caller's mistake, not ours. Reporting it as a 500 would tell the
		// merchant the save "failed" with no way to tell a typo from an
		// outage — and the picker's whole point is that the id came from a
		// list we handed them, so a miss here means the warehouse was
		// archived or removed underneath them.
		if errors.Is(txErr, warehouse.ErrNotFound) {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"error":   "validation_failed",
				"message": "that warehouse no longer exists — pick another on the Warehouses page",
				"details": gin.H{"field": "warehouse_id"},
			})
			return
		}
		h.logger.Error("save shipping config", "store_id", store.ID, "provider", provider, "err", txErr)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to save shipping configuration",
		})
		return
	}

	// Push the merchant's pickup location to the carrier so one.delhivery.com
	// → Settings → Pickup Locations stays in lockstep with the admin UI.
	// Detached from the request context: Delhivery's clientwarehouse
	// endpoints can be slow or transiently unavailable, and we don't want
	// that to fail the admin save — the DB row is already committed.
	if provider != "shipengine" && provider != "easyship" {
		h.syncWarehouseAsync(provider, cfg.Mode, apiKeyEnc, secretKeyEnc, cfg)
	}
	response := h.toShippingResponse(c.Request.Context(), cfg)
	response.Station = setup
	c.JSON(http.StatusOK, gin.H{"data": response})
}

// syncWarehouseAsync pushes the admin's warehouse address to the carrier
// in a background goroutine with a detached 30s context. Failures only
// log — the DB row is the source of truth and the merchant's save has
// already succeeded. See (*ShippingSettingsHandler).buildCarrierForSync
// for the credential-resolution path.
func (h *ShippingSettingsHandler) syncWarehouseAsync(
	provider, mode, apiKeyRef, secretKeyRef string,
	cfg ShippingCarrierConfigRow,
) {
	if cfg.WarehouseID == nil {
		// No linked warehouse — nothing to key the carrier sync on. Upsert
		// only sets WarehouseID when req.WarehouseName was non-blank, so
		// this mirrors the old "skip on blank name" guard exactly.
		return
	}
	bgwork.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		wh, err := h.resolveWarehouseForSync(ctx, cfg)
		if err != nil {
			// warehouse_id set but the row is gone (FK is ON DELETE SET
			// NULL, so unlikely but possible) — nothing to sync.
			h.logger.Warn("warehouse sync: warehouse_id has no matching row",
				"store_id", cfg.StoreID.String(), "warehouse_id", cfg.WarehouseID.String(), "err", err)
			return
		}
		carrier, err := h.buildCarrierForSync(ctx, provider, mode, apiKeyRef, secretKeyRef)
		if err != nil {
			h.logger.Warn("warehouse sync: build carrier failed",
				"provider", provider, "store_id", cfg.StoreID.String(), "err", err)
			return
		}
		syncer, ok := carrier.(shipping.WarehouseSyncer)
		if !ok {
			// Not all carriers support warehouse sync — this is fine,
			// silently no-op. Delhivery is the only implementor today.
			return
		}
		if err := syncer.UpsertWarehouse(ctx, wh); err != nil {
			h.logger.Warn("warehouse sync: upsert failed",
				"provider", provider, "store_id", cfg.StoreID.String(),
				"warehouse", wh.Name, "err", err)
			return
		}
		h.logger.Info("warehouse sync: upsert succeeded",
			"provider", provider, "store_id", cfg.StoreID.String(),
			"warehouse", wh.Name)
	})
}

// resolveWarehouseForSync builds the shipping.Warehouse pushed to the
// carrier from the store-level warehouses row. #484 (the contract half of
// #177) removed the legacy warehouse_* column fallback: those columns are
// no longer read anywhere, which is what makes dropping them in a later
// migration safe.
//
// cfg is read back from the DB inside the same Upsert transaction that
// just wrote it (see Upsert above), so cfg.WarehouseID is already
// populated when this runs — the caller (syncWarehouseAsync) already
// skips the sync entirely when it's nil.
func (h *ShippingSettingsHandler) resolveWarehouseForSync(ctx context.Context, cfg ShippingCarrierConfigRow) (shipping.Warehouse, error) {
	wh, err := h.warehouseRepo.ByID(ctx, h.db, cfg.WarehouseID.String())
	if err != nil {
		return shipping.Warehouse{}, err
	}
	return shipping.Warehouse{
		Name:          wh.Name,
		Phone:         wh.Phone,
		Email:         wh.Email,
		Address:       strings.TrimSpace(wh.Line1 + " " + wh.Line2),
		City:          wh.City,
		PinCode:       wh.PostalCode,
		CountryCode:   wh.CountryCode,
		Region:        wh.Region,
		ContactPerson: wh.ContactPerson,
	}, nil
}

// buildCarrierForSync resolves the stored credential references to
// plaintext and constructs a carrier client ready for outbound calls.
// Mirrors the read path used by the shipments handler (see
// maybeRewrapCarrierCreds there) except we don't lazy-rewrap on save —
// the settings.Upsert write path is already authoritative.
func (h *ShippingSettingsHandler) buildCarrierForSync(
	ctx context.Context,
	provider, mode, apiKeyRef, secretKeyRef string,
) (shipping.Carrier, error) {
	apiKey, err := h.resolveCred(ctx, apiKeyRef)
	if err != nil {
		return nil, err
	}
	var secretKey string
	if secretKeyRef != "" {
		secretKey, err = h.resolveCred(ctx, secretKeyRef)
		if err != nil {
			return nil, err
		}
	}
	return shipping.NewCarrier(provider, apiKey, secretKey, mode)
}

// resolveCred routes a stored credential reference to plaintext. Uses
// the Store when wired (handles both gsm:// and legacy inline refs),
// falling back to the Encryptor path so inline-mode deployments and
// tests that only supply an Encryptor continue to work.
func (h *ShippingSettingsHandler) resolveCred(ctx context.Context, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	if h.secretStore != nil {
		return h.secretStore.Get(ctx, ref)
	}
	return h.encryptor.Decrypt(ref)
}

// Delete handles DELETE /settings/shipping/:provider — removes the config row.
func (h *ShippingSettingsHandler) Delete(c *gin.Context) {
	if automatedDeliveryDisabled(c, h.manualDelivery) {
		return
	}
	store := credentialStore(c)
	if store == nil {
		return
	}
	provider := strings.ToLower(c.Param("provider"))
	if provider == "shiprocket" {
		c.AbortWithStatus(403)
		return
	}
	if provider == "shippit" {
		c.JSON(http.StatusConflict, gin.H{"error": "shippit_disconnect_requires_review", "message": "Contact support to disconnect Shippit while preserving existing shipments and tracking."})
		return
	}

	if shipping.IsManagedProvider(provider) {
		c.JSON(http.StatusForbidden, gin.H{"code": "managed_shipping_read_only", "message": "Mark8ly shipping is managed by the platform and cannot be changed or removed."})
		return
	}

	if provider == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "provider is required",
		})
		return
	}

	storeUUID, _ := uuid.Parse(store.ID)
	var existing ShippingCarrierConfigRow
	_ = h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, provider).
		First(&existing).Error
	res := h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, provider).
		Delete(&ShippingCarrierConfigRow{})
	if res.Error != nil {
		h.logger.Error("delete shipping config", "store_id", store.ID, "provider", provider, "err", res.Error)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to delete shipping configuration",
		})
		return
	}
	if res.RowsAffected == 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
			"error":   "not_found",
			"message": "shipping configuration not found for carrier " + provider,
		})
		return
	}

	if h.secretStore != nil {
		if err := h.secretStore.Destroy(c.Request.Context(), existing.APIKeyEncrypted); err != nil {
			h.logger.Warn("destroy shipping api_key secret", "store_id", store.ID, "provider", provider, "err", err)
		}
		if err := h.secretStore.Destroy(c.Request.Context(), existing.SecretKeyEncrypted); err != nil {
			h.logger.Warn("destroy shipping secret_key secret", "store_id", store.ID, "provider", provider, "err", err)
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": gin.H{"deleted": true}})
}

// ---------------------------------------------------------------------------
// TaxSettingsHandler
// ---------------------------------------------------------------------------

// TaxSettingsHandler provides read/write for per-store tax configuration.
type TaxSettingsHandler struct {
	db          *gorm.DB
	countryRepo country.Repository
	encryptor   crypto.Encryptor
	secretStore carriersecrets.Store
	logger      *slog.Logger
}

// NewTaxSettingsHandler constructs a TaxSettingsHandler.
func NewTaxSettingsHandler(db *gorm.DB, countryRepo country.Repository, enc crypto.Encryptor, logger *slog.Logger) *TaxSettingsHandler {
	return &TaxSettingsHandler{db: db, countryRepo: countryRepo, encryptor: enc, logger: logger}
}

// WithSecretStore wires a carriersecrets.Store for TaxJar credentials.
// Chainable.
func (h *TaxSettingsHandler) WithSecretStore(s carriersecrets.Store) *TaxSettingsHandler {
	h.secretStore = s
	return h
}

// putCredential is the tax-side equivalent of the shipping/payment helpers.
func (h *TaxSettingsHandler) putCredential(ctx context.Context, tenantID, provider, field, plaintext string) (string, error) {
	if h.secretStore != nil {
		return h.secretStore.Put(ctx, carriersecrets.Scope{
			TenantID: tenantID,
			Domain:   "tax",
			Provider: provider,
			Field:    field,
		}, plaintext)
	}
	return h.encryptor.Encrypt(plaintext)
}

func (h *TaxSettingsHandler) maskKeyField(ctx context.Context, ref string) string {
	if h.secretStore != nil {
		return maskStoredKey(ctx, h.secretStore, ref)
	}
	return maskEncryptedKey(h.encryptor, ref)
}

// TaxProviderConfigRow mirrors tax.TaxProviderConfig but is local to avoid
// import coupling on the stateless tax repository signature.
type TaxProviderConfigRow struct {
	ID              uuid.UUID `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()"`
	TenantID        uuid.UUID `gorm:"column:tenant_id;type:uuid;not null"`
	StoreID         uuid.UUID `gorm:"column:store_id;type:uuid;not null"`
	Provider        string    `gorm:"column:provider;type:varchar(40);not null"`
	APIKeyEncrypted string    `gorm:"column:api_key_encrypted;type:text"`
	Mode            string    `gorm:"column:mode;type:varchar(20);not null;default:live"`
	IsActive        bool      `gorm:"column:is_active;type:boolean;not null;default:true"`
	CreatedAt       time.Time `gorm:"column:created_at;not null;default:now()"`
	UpdatedAt       time.Time `gorm:"column:updated_at;not null;default:now()"`
}

func (TaxProviderConfigRow) TableName() string { return "tax_provider_configs" }

// taxSettingsResponse is the composite tax configuration view for a store.
type taxSettingsResponse struct {
	Strategy string        `json:"strategy"`
	Rate     *float64      `json:"rate,omitempty"`
	TaxJar   *taxJarStatus `json:"taxjar,omitempty"`
	IndiaGST *indiaGSTInfo `json:"india_gst,omitempty"`
}

type taxJarStatus struct {
	Configured bool   `json:"configured"`
	APIKey     string `json:"api_key,omitempty"`
	Mode       string `json:"mode,omitempty"`
	IsActive   bool   `json:"is_active"`
}

type indiaGSTInfo struct {
	Description string `json:"description"`
}

// Get handles GET /settings/tax — returns the tax configuration for the store
// based on the store's country: strategy, rate (flat), TaxJar status (US),
// or GST info (IN).
func (h *TaxSettingsHandler) Get(c *gin.Context) {
	store := credentialStore(c)
	if store == nil {
		return
	}

	supported, err := h.countryRepo.GetByCode(c.Request.Context(), store.CountryCode)
	if err != nil {
		h.logger.Error("lookup country for tax settings", "country", store.CountryCode, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to load tax configuration",
		})
		return
	}

	resp := taxSettingsResponse{
		Strategy: supported.TaxStrategy,
		Rate:     supported.TaxRate,
	}

	// US stores: show TaxJar config status.
	if supported.TaxStrategy == "taxjar" {
		storeUUID, _ := uuid.Parse(store.ID)
		var cfg TaxProviderConfigRow
		lookupErr := h.db.WithContext(c.Request.Context()).
			Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, "taxjar").
			First(&cfg).Error

		tj := &taxJarStatus{Configured: false, IsActive: false}
		if lookupErr == nil {
			tj.Configured = true
			tj.APIKey = h.maskKeyField(c.Request.Context(), cfg.APIKeyEncrypted)
			tj.Mode = cfg.Mode
			tj.IsActive = cfg.IsActive
		} else if !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			h.logger.Error("lookup taxjar config", "store_id", store.ID, "err", lookupErr)
		}
		resp.TaxJar = tj
	}

	// India stores: show GST info.
	if supported.TaxStrategy == "india_gst" {
		resp.IndiaGST = &indiaGSTInfo{
			Description: "GST rates are determined per-product via HSN code and gst_rate fields",
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// taxJarUpsertRequest is the request body for PUT /settings/tax/taxjar.
type taxJarUpsertRequest struct {
	APIKey string `json:"api_key" binding:"required"`
	Mode   string `json:"mode"    binding:"required,oneof=test live"`
}

// UpsertTaxJar handles PUT /settings/tax/taxjar — create or update the TaxJar
// API configuration. Only allowed for US stores (tax_strategy = "taxjar").
func (h *TaxSettingsHandler) UpsertTaxJar(c *gin.Context) {
	store := credentialStore(c)
	if store == nil {
		return
	}

	// Verify the store's country uses TaxJar strategy.
	supported, err := h.countryRepo.GetByCode(c.Request.Context(), store.CountryCode)
	if err != nil {
		h.logger.Error("lookup country for taxjar upsert", "country", store.CountryCode, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to validate tax configuration",
		})
		return
	}
	if supported.TaxStrategy != "taxjar" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "TaxJar configuration is only available for stores in countries with taxjar strategy (e.g. US)",
		})
		return
	}

	var req taxJarUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": err.Error(),
		})
		return
	}

	storeUUID, _ := uuid.Parse(store.ID)
	tenantUUID, _ := uuid.Parse(store.TenantID)

	// Route through the carriersecrets.Store when wired, falling
	// back to the envelope encryptor for dev/CI.
	apiKeyEnc, err := h.putCredential(c.Request.Context(), store.TenantID, "taxjar", "api_key", req.APIKey)
	if err != nil {
		h.logger.Error("persist taxjar api_key", "store_id", store.ID, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to secure TaxJar configuration",
		})
		return
	}

	cfg := TaxProviderConfigRow{
		TenantID:        tenantUUID,
		StoreID:         storeUUID,
		Provider:        "taxjar",
		APIKeyEncrypted: apiKeyEnc,
		Mode:            req.Mode,
		IsActive:        true,
	}

	result := h.db.WithContext(c.Request.Context()).
		Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, "taxjar").
		First(&TaxProviderConfigRow{})

	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		cfg.ID = uuid.New()
		if err := h.db.WithContext(c.Request.Context()).Create(&cfg).Error; err != nil {
			h.logger.Error("create taxjar config", "store_id", store.ID, "err", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error":   "internal",
				"message": "failed to save TaxJar configuration",
			})
			return
		}
	} else if result.Error != nil {
		h.logger.Error("lookup taxjar config", "store_id", store.ID, "err", result.Error)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to save TaxJar configuration",
		})
		return
	} else {
		updates := map[string]any{
			"api_key_encrypted": apiKeyEnc,
			"mode":              req.Mode,
			"is_active":         true,
			"updated_at":        time.Now(),
		}
		if err := h.db.WithContext(c.Request.Context()).
			Model(&TaxProviderConfigRow{}).
			Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, "taxjar").
			Updates(updates).Error; err != nil {
			h.logger.Error("update taxjar config", "store_id", store.ID, "err", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error":   "internal",
				"message": "failed to save TaxJar configuration",
			})
			return
		}
		h.db.WithContext(c.Request.Context()).
			Where("tenant_id = ? AND store_id = ? AND provider = ?", store.TenantID, storeUUID, "taxjar").
			First(&cfg)
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"provider":  "taxjar",
			"api_key":   h.maskKeyField(c.Request.Context(), cfg.APIKeyEncrypted),
			"mode":      cfg.Mode,
			"is_active": cfg.IsActive,
		},
	})
}

func (h *ShippingSettingsHandler) WithManagedShipping(catalog *shipping.ManagedCatalog) *ShippingSettingsHandler {
	h.managed = catalog
	return h
}

// testRazorpay checks the stored Razorpay keys with Razorpay.
func (h *PaymentSettingsHandler) testRazorpay(ctx context.Context, cfg PaymentGatewayConfig) testConnectionResponse {
	keyID, err := h.resolveCredential(ctx, cfg.APIKeyEncrypted)
	if err != nil {
		h.logger.Warn("resolve razorpay key id for test", "store_id", cfg.StoreID, "err", err)
		return testConnectionResponse{Error: "We couldn't read your saved keys. Paste them again and save."}
	}
	secret, err := h.resolveCredential(ctx, cfg.SecretKeyEncrypted)
	if err != nil || secret == "" {
		return testConnectionResponse{Error: "We couldn't read your saved keys. Paste them again and save."}
	}
	switch err := h.checkRazorpayKeys(ctx, keyID, secret, cfg.Mode); {
	case errors.Is(err, payment.ErrKeysRejected):
		return testConnectionResponse{Error: msgRazorpayRejected}
	case err != nil:
		return testConnectionResponse{Error: "We couldn't reach Razorpay. Try again in a minute."}
	}
	return testConnectionResponse{Success: true}
}

func connectionOf(cfg PaymentGatewayConfig) string {
	if (cfg.StripeAccountID != nil && *cfg.StripeAccountID != "") || (cfg.SquareMerchantID != nil && *cfg.SquareMerchantID != "") {
		return "connect"
	}
	return "keys"
}
