// Package storefront — webhooks.go: payment-provider webhook receiver.
//
// Two routes mount here:
//
//	POST /api/v1/webhooks/:storeSlug/:provider   — scoped (preferred)
//	POST /api/v1/webhooks/:provider              — legacy, fail-closed on ambiguity
//
// The scoped form resolves the store from :storeSlug and looks up the
// payment gateway config by (store_id, provider). The legacy form
// queries by provider alone; it returns 200 "ambiguous" and drops the
// event when more than one tenant has an active config for the same
// provider — this closes the cross-tenant webhook-spoofing gap flagged
// in the 2026-04-10 prod-readiness spec §2.3. New merchant onboarding
// must use the scoped URL.
//
// Webhook routes sit at the API root (not under
// /storefront/stores/:storeSlug/...) because providers send callbacks
// to a URL baked into their dashboard config.
package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/giftcard"
	"github.com/mark8ly/marketplace-api/internal/loyalty"
	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/orderdoc"
	"github.com/mark8ly/marketplace-api/internal/payment"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
	"github.com/mark8ly/marketplace-api/pkg/bgwork"
)

// webhookGatewayConfigRow is a read-only projection of payment_gateway_configs
// used to look up the webhook secret for signature verification.
// ID + TenantID are loaded so MaybeRewrap can scope the lazy migration
// and we know which row to UPDATE when rewriting a legacy inline reference.
// WebhookSecretEncrypted is preferred over SecretKeyEncrypted when
// non-empty (spec §2.6).
type webhookGatewayConfigRow struct {
	ID                     string    `gorm:"column:id"`
	TenantID               string    `gorm:"column:tenant_id"`
	StoreID                uuid.UUID `gorm:"column:store_id"`
	Provider               string    `gorm:"column:provider"`
	APIKey                 string    `gorm:"column:api_key_encrypted"`
	SecretKeyEncrypted     string    `gorm:"column:secret_key_encrypted"`
	WebhookSecretEncrypted string    `gorm:"column:webhook_secret_encrypted"`
	Mode                   string    `gorm:"column:mode"`
	IsActive               bool      `gorm:"column:is_active"`
	StripeAccountID        *string   `gorm:"column:stripe_account_id"`
	// signingOverride, when set, verifies with this secret instead of the
	// row's (Connect events are signed by the platform's Connect endpoint).
	signingOverride string `gorm:"-"`
}

func (webhookGatewayConfigRow) TableName() string { return "payment_gateway_configs" }

// WebhookHandler processes provider webhook callbacks.
type WebhookHandler struct {
	db *gorm.DB
	// connectWebhookSecret signs events from sellers' connected Stripe
	// accounts (the platform Connect endpoint). Empty: Connect events ignored.
	connectWebhookSecret string
	orderSvc             *order.Service
	storeCache           *stores.SlugCache     // optional — enables the /webhooks/:storeSlug/:provider scoped route
	giftCardSvc          *giftcard.Service     // optional — when set, gift card checkout events activate cards
	loyaltySvc           *loyalty.Service      // optional — when set, awards points after payment success
	notify               *notification.Service // optional — nil-safe; emits payment_received on success
	docMailer            *orderdoc.Service     // optional — when set, fires the invoice email after a payment succeeds (the "order placed" customer-facing receipt for the buyer)
	encryptor            crypto.Encryptor      // optional — decrypts payment gateway secret_key_encrypted
	// secretStore, when non-nil, resolves gsm:// references as well as
	// legacy inline ciphertext. The Encryptor path stays as a fallback
	// so inline-mode deployments and tests keep working.
	secretStore carriersecrets.Store
	logger      *slog.Logger
	// paypalBaseURL, when set, points PayPal calls at another host (tests).
	paypalBaseURL string
	// squareBaseURL, when set, points Square calls at another host (tests).
	squareBaseURL string
	// Connect with Square: the platform subscription's signature key and the
	// exact notification URL Square signs.
	squareSignatureKey, squareNotificationURL string
}

// WithPayPalBaseURL points PayPal API calls at another host (tests).
func (h *WebhookHandler) WithPayPalBaseURL(u string) *WebhookHandler {
	h.paypalBaseURL = u
	return h
}

// pointPayPal applies the test host override to a PayPal gateway.
func (h *WebhookHandler) pointPayPal(gw payment.Gateway) {
	if pg, ok := gw.(*payment.PayPalGateway); ok && h.paypalBaseURL != "" {
		pg.WithBaseURL(h.paypalBaseURL)
	}
	if sg, ok := gw.(*payment.SquareGateway); ok && h.squareBaseURL != "" {
		sg.WithBaseURL(h.squareBaseURL)
	}
}

// NewWebhookHandler constructs a WebhookHandler.
func NewWebhookHandler(db *gorm.DB, orderSvc *order.Service, logger *slog.Logger) *WebhookHandler {
	return &WebhookHandler{db: db, orderSvc: orderSvc, logger: logger}
}

// WithStoreCache wires the slug→store lookup used by the scoped
// /webhooks/:storeSlug/:provider route. Without it, only the legacy
// unscoped route is served (fail-closed on ambiguity).
func (h *WebhookHandler) WithStoreCache(c *stores.SlugCache) *WebhookHandler {
	h.storeCache = c
	return h
}

// WithEncryptor attaches the envelope-encryption decoder used to unwrap
// payment-gateway secret keys before HMAC signature verification. The column
// `payment_gateway_configs.secret_key_encrypted` is written via
// crypto.Encryptor.Encrypt in admin/settings, so webhook verification must
// decrypt before feeding the secret into hmac.New. Without this, signatures
// are computed against the CIPHERTEXT and every real provider webhook 401s.
func (h *WebhookHandler) WithEncryptor(enc crypto.Encryptor) *WebhookHandler {
	h.encryptor = enc
	return h
}

// WithSecretStore wires a carriersecrets.Store so webhook signature
// verification can resolve gsm:// references and lazily rewrite legacy
// noop:/aes: rows to gsm://. Chainable.
func (h *WebhookHandler) WithSecretStore(s carriersecrets.Store) *WebhookHandler {
	h.secretStore = s
	return h
}

// decryptAPIKey resolves a stored carrier-config reference to plaintext.
// Prefers the carriersecrets.Store when wired (handles gsm:// + legacy
// inline) and falls back to the Encryptor path for inline-mode
// deployments. An empty input is passed through so tests that stub
// plaintext columns keep working.
func (h *WebhookHandler) decryptAPIKey(ctx context.Context, stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if h.secretStore != nil {
		return h.secretStore.Get(ctx, stored)
	}
	if h.encryptor == nil {
		return stored, nil
	}
	return h.encryptor.Decrypt(stored)
}

// maybeRewrapWebhookRow migrates legacy inline references on a
// payment_gateway_configs row to gsm://. Best-effort — failures only
// log because the read already succeeded.
func (h *WebhookHandler) maybeRewrapWebhookRow(ctx context.Context, cfg webhookGatewayConfigRow, apiKey, secretKey string) {
	if h.secretStore == nil || cfg.ID == "" || cfg.TenantID == "" {
		return
	}
	rw, ok := h.secretStore.(carriersecrets.Rewrapper)
	if !ok {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.APIKey, carriersecrets.Scope{
		TenantID: cfg.TenantID,
		Domain:   "payment",
		Provider: cfg.Provider,
		Field:    "api_key",
	}, apiKey); changed {
		if err := h.db.WithContext(ctx).
			Table("payment_gateway_configs").
			Where("id = ?", cfg.ID).
			Update("api_key_encrypted", newRef).Error; err != nil {
			h.logError("webhook: rewrap api_key persist failed", "id", cfg.ID, "err", err)
		}
	}
	if cfg.SecretKeyEncrypted == "" {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.SecretKeyEncrypted, carriersecrets.Scope{
		TenantID: cfg.TenantID,
		Domain:   "payment",
		Provider: cfg.Provider,
		Field:    "secret_key",
	}, secretKey); changed {
		if err := h.db.WithContext(ctx).
			Table("payment_gateway_configs").
			Where("id = ?", cfg.ID).
			Update("secret_key_encrypted", newRef).Error; err != nil {
			h.logError("webhook: rewrap secret_key persist failed", "id", cfg.ID, "err", err)
		}
	}
}

// WithNotifier attaches the notification service so payment-succeeded
// events fire in-app notifications. Nil-safe.
func (h *WebhookHandler) WithNotifier(svc *notification.Service) *WebhookHandler {
	h.notify = svc
	return h
}

// WithGiftCardService attaches the gift card service so webhook events
// carrying `gift_card_id` metadata can activate pending cards.
func (h *WebhookHandler) WithGiftCardService(svc *giftcard.Service) *WebhookHandler {
	h.giftCardSvc = svc
	return h
}

// WithDocMailer attaches the orderdoc service so the webhook can fire
// the customer-facing invoice email immediately after a payment is
// captured and the order transitions to confirmed. This is the
// "buyer placed an order, here's their invoice" receipt — distinct
// from the post-delivery receipt PDF that fires from the shipment-
// status handler. Nil-safe; without it the dispatch is skipped and
// invoices only go out via the admin "Email to customer" affordance
// or the auto-fire that the OrdersHandler.Confirm path triggers when
// a merchant manually clicks Confirm.
func (h *WebhookHandler) WithDocMailer(svc *orderdoc.Service) *WebhookHandler {
	h.docMailer = svc
	return h
}

// WithLoyaltyService attaches the loyalty service so payment-succeeded
// events award points to enrolled customers. Idempotent — retries are safe.
func (h *WebhookHandler) WithLoyaltyService(svc *loyalty.Service) *WebhookHandler {
	h.loyaltySvc = svc
	return h
}

// HandleWebhook handles POST /api/v1/webhooks/:provider — legacy route.
//
// **Deprecated.** Prefer /api/v1/webhooks/:storeSlug/:provider
// (HandleScopedWebhook). This variant only processes events when
// exactly one active gateway config exists for the given provider
// across the whole database — otherwise it fails closed with a log
// line and drops the event, because picking "first active" would let
// a webhook for tenant A match tenant B's config (cross-tenant data
// leak; see 2026-04-10 prod-readiness spec §2.3).
//
// The handler always returns 200 to the provider, even when internal
// processing fails. Returning a non-2xx causes providers to retry,
// which is worse than logging and investigating.
func (h *WebhookHandler) HandleWebhook(c *gin.Context) {
	provider := strings.ToLower(c.Param("provider"))
	if provider == "" {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}

	// Read raw body for signature verification. Must happen before any
	// JSON binding consumes the reader.
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		h.logError("webhook: failed to read body", "provider", provider, "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}
	defer c.Request.Body.Close()

	ctx := c.Request.Context()

	// Ambiguity check: count active configs for this provider. If more
	// than one tenant serves this provider, we cannot safely guess which
	// store the callback belongs to, so we fail closed. Merchants must
	// migrate to /webhooks/:storeSlug/:provider.
	var activeCount int64
	if err := h.db.WithContext(ctx).
		Table("payment_gateway_configs").
		Where("provider = ? AND is_active = true", provider).
		Count(&activeCount).Error; err != nil {
		h.logError("webhook: count active configs failed",
			"provider", provider, "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}
	if activeCount == 0 {
		h.logError("webhook: no active gateway config", "provider", provider)
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	if activeCount > 1 {
		h.logError("webhook: ambiguous gateway config — multiple active tenants; migrate merchant to /webhooks/:storeSlug/:provider",
			"provider", provider, "active_count", activeCount)
		c.JSON(http.StatusOK, gin.H{"status": "ambiguous_store_configs"})
		return
	}

	var cfg webhookGatewayConfigRow
	if err := h.db.WithContext(ctx).
		Where("provider = ? AND is_active = true", provider).
		First(&cfg).Error; err != nil {
		h.logError("webhook: gateway config fetch failed",
			"provider", provider, "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}

	if h.logger != nil {
		h.logger.Warn("webhook: using legacy unscoped route — migrate this merchant to /webhooks/:storeSlug/:provider",
			"provider", provider, "store_id", cfg.StoreID.String())
	}

	h.processWithConfig(c, ctx, provider, body, cfg)
}

// HandleScopedWebhook handles POST /api/v1/webhooks/:storeSlug/:provider
// — the preferred route. Resolves the store from the slug, then looks
// up the gateway config scoped by store_id. Cross-tenant webhook
// spoofing is impossible because the config is hard-pinned to the
// store named in the URL.
func (h *WebhookHandler) HandleScopedWebhook(c *gin.Context) {
	storeSlug := strings.ToLower(c.Param("storeSlug"))
	provider := strings.ToLower(c.Param("provider"))
	if storeSlug == "" || provider == "" {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	if h.storeCache == nil {
		h.logError("webhook: scoped route hit but storeCache not wired",
			"provider", provider, "store_slug", storeSlug)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		h.logError("webhook: failed to read body",
			"provider", provider, "store_slug", storeSlug, "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}
	defer c.Request.Body.Close()

	ctx := c.Request.Context()

	store, err := h.storeCache.Get(ctx, storeSlug)
	if err != nil {
		if errors.Is(err, stores.ErrNotFound) {
			c.JSON(http.StatusOK, gin.H{"status": "ignored"})
			return
		}
		h.logError("webhook: store lookup failed",
			"provider", provider, "store_slug", storeSlug, "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}
	if store == nil {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	storeID, perr := uuid.Parse(store.ID)
	if perr != nil {
		h.logError("webhook: store row has invalid UUID",
			"provider", provider, "store_slug", storeSlug, "raw_id", store.ID, "err", perr)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}

	var cfg webhookGatewayConfigRow
	if err := h.db.WithContext(ctx).
		Where("store_id = ? AND provider = ? AND is_active = true", storeID, provider).
		First(&cfg).Error; err != nil {
		h.logError("webhook: no active gateway config for (store, provider)",
			"provider", provider, "store_slug", storeSlug, "store_id", storeID.String(), "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}

	h.processWithConfig(c, ctx, provider, body, cfg)
}

// processWithConfig runs the common decrypt, rewrap, verify, idempotency,
// and dispatch flow once a webhook has been matched to a (store,
// provider, config) tuple by one of the route entrypoints. Prefers
// WebhookSecretEncrypted over SecretKeyEncrypted (spec §2.6); legacy
// merchants without a dedicated webhook secret keep working.
func (h *WebhookHandler) processWithConfig(c *gin.Context, ctx context.Context, provider string, body []byte, cfg webhookGatewayConfigRow) {
	apiKey, err := h.decryptAPIKey(carriersecrets.ForStripe(ctx, provider, cfg.TenantID, cfg.StoreID.String(), cfg.Mode, "api_key"), cfg.APIKey)
	if err != nil {
		h.logError("webhook: api_key decrypt failed",
			"provider", provider, "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}

	// Choose signing secret: prefer webhook_secret when configured.
	signingCipher := cfg.WebhookSecretEncrypted
	signingField := "webhook_secret"
	if signingCipher == "" {
		signingCipher = cfg.SecretKeyEncrypted
		signingField = "secret_key"
	}
	signingSecret, err := h.decryptAPIKey(carriersecrets.ForStripe(ctx, provider, cfg.TenantID, cfg.StoreID.String(), cfg.Mode, signingField), signingCipher)
	if err != nil {
		h.logError("webhook: signing_secret decrypt failed",
			"provider", provider, "field", signingField, "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}
	// Still decrypt the raw secret_key for the rewrap migration path so
	// MaybeRewrap can migrate both fields independently.
	secretKey, err := h.decryptAPIKey(ctx, cfg.SecretKeyEncrypted)
	if err != nil {
		h.logError("webhook: secret_key decrypt failed",
			"provider", provider, "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}

	// Lazy migration: rewrite legacy inline refs to gsm://.
	h.maybeRewrapWebhookRow(ctx, cfg, apiKey, secretKey)
	if cfg.signingOverride != "" {
		signingSecret = cfg.signingOverride
	}

	// Instantiate the gateway for verification. PayPal checks an event by
	// reading the order back from its API, which needs the client secret.
	// Square events arrive on the platform endpoint, already signature-checked,
	// and are read back with the seller's token; its row has no signing secret.
	gatewaySecret := signingSecret
	if provider == "paypal" || provider == "square" {
		gatewaySecret = secretKey
	}
	gateway, err := payment.NewGateway(provider, apiKey, gatewaySecret, cfg.Mode)
	if err != nil {
		h.logError("webhook: gateway instantiation failed",
			"provider", provider, "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}
	h.pointPayPal(gateway)

	signature := extractWebhookSignature(c, provider)

	evt, err := gateway.VerifyWebhook(ctx, body, signature)
	if err != nil {
		h.logError("webhook: signature verification failed",
			"provider", provider, "err", err)
		// PayPal events are checked by asking PayPal, and the check may
		// capture the money. A failed check asks PayPal to retry, since
		// nothing else would record that payment; a forged event just
		// fails again.
		if provider == "paypal" || provider == "square" {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "retry"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "rejected"})
		return
	}

	// An event signed with this store's secret acts on this store's orders
	// only: metadata.order_id is set by whoever created the payment.
	if !h.orderBelongsToStore(ctx, evt.OrderID, cfg.StoreID) {
		h.logError("webhook: order is not this store's; ignored",
			"provider", provider, "store_id", cfg.StoreID.String(), "event_id", evt.ProviderEventID)
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}

	// Read-back providers: a payment must cover the order before it counts.
	if (provider == "square" || provider == "paypal") && evt.EventType == "payment.succeeded" &&
		!h.readBackCoversOrder(ctx, provider, cfg.StoreID, evt) {
		h.logError("webhook: provider payment does not match the order",
			"provider", provider, "order_id", evt.OrderID, "amount", evt.Amount.String(), "currency", evt.CurrencyCode)
		c.JSON(http.StatusOK, gin.H{"status": "mismatch"})
		return
	}

	// Keep the verified event envelope and local correlation only. Raw
	// bodies may contain cardholder details, client secrets and free text.
	summary := map[string]string{"store_id": cfg.StoreID.String()}
	if id, err := uuid.Parse(evt.OrderID); err == nil && id != uuid.Nil {
		summary["order_id"] = id.String()
	}
	history, _ := json.Marshal(summary)

	// Idempotency check: INSERT ON CONFLICT DO NOTHING via unique index on
	// (provider, provider_event_id).
	insertResult := h.db.WithContext(ctx).Exec(
		`INSERT INTO webhook_events (id, provider, provider_event_id, event_type, payload, status, created_at)
		 VALUES (gen_random_uuid(), ?, ?, ?, ?::jsonb, 'received', now())
		 ON CONFLICT (provider, provider_event_id) DO NOTHING`,
		provider, evt.ProviderEventID, evt.EventType, string(history),
	)
	if insertResult.Error != nil {
		h.logError("webhook: failed to insert event record",
			"provider", provider,
			"event_id", evt.ProviderEventID,
			"err", insertResult.Error)
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}
	if insertResult.RowsAffected == 0 {
		c.JSON(http.StatusOK, gin.H{"status": "duplicate"})
		return
	}

	h.processEvent(ctx, provider, evt)

	// Mark event as processed.
	_ = h.db.WithContext(ctx).Exec(
		`UPDATE webhook_events SET status = 'processed', processed_at = now()
		 WHERE provider = ? AND provider_event_id = ?`,
		provider, evt.ProviderEventID,
	)

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// processEvent handles the business logic for each webhook event type.
// Errors are logged but never surfaced to the provider.
//
// Gift card events are routed based on the `gift_card_id` metadata key —
// both checkout.session.* and payment_intent.* can be the trigger,
// depending on whether the buyer used Stripe Checkout (hosted) or
// Elements (embedded).
func (h *WebhookHandler) processEvent(ctx context.Context, provider string, evt *payment.WebhookEvent) {
	// Gift card dispatch takes priority when the metadata is present —
	// we don't want to fall through to order.Confirm for a card that has
	// no matching order row.
	if gcID := evt.Metadata["gift_card_id"]; gcID != "" {
		h.handleGiftCardEvent(ctx, provider, evt, gcID)
		return
	}

	switch evt.EventType {
	case "checkout.completed":
		// For product checkouts, if the session carried an order_id, treat
		// it the same as payment.succeeded. (Gift cards were already
		// short-circuited above.)
		if evt.OrderID != "" {
			h.handlePaymentSucceeded(ctx, provider, evt)
		}
	case "payment.succeeded":
		h.handlePaymentSucceeded(ctx, provider, evt)
	case "payment.failed", "checkout.failed", "checkout.expired":
		h.handlePaymentFailed(ctx, provider, evt)
	case "refund.succeeded":
		h.handleRefundSucceeded(ctx, provider, evt)
	case "payment.pending":
		// Not paid yet (a PayPal capture still clearing); the completion event follows.
		h.handlePaymentProcessing(ctx, provider, evt)
	default:
		h.logError("webhook: unhandled event type",
			"provider", provider,
			"event_type", evt.EventType,
			"event_id", evt.ProviderEventID)
	}
}

// giftCardRefundFrom translates a `refund.succeeded` webhook event into the
// correlation reference and the refund input for giftcard.RefundPurchase.
//
// The merchant refunded the CARD PURCHASE itself, so value has to come off
// the balance — otherwise the card still spends money that was handed back.
// But only a FULL refund voids the card: Stripe fires `charge.refunded` for
// partial refunds too, so acting on the event type alone destroys a
// customer's whole remaining balance over a fractional refund.
//
// When the event cannot support that distinction this returns a non-empty
// reason and the caller must do NOTHING. Guessing "full" is exactly the bug
// this path exists to prevent, and guessing "partial" has no amount to work
// with. Leaving the card alone and logging loudly is the only honest option
// — the merchant can disable it from the admin gift-card screen meanwhile.
//
// Providers that cannot report an amount breakdown (Razorpay, PayPal) land
// here with a nil evt.Refund and are refused, by design.
func giftCardRefundFrom(evt *payment.WebhookEvent) (ref string, in giftcard.PurchaseRefund, reason string) {
	ref = evt.SessionID
	if ref == "" {
		ref = evt.ProviderPaymentID
	}
	if ref == "" {
		return "", in, "missing correlation id"
	}
	if evt.Refund == nil {
		return "", in, "provider reported no refund amount breakdown"
	}
	if !evt.Refund.RefundedTotal.IsPositive() {
		return "", in, "refunded amount is not positive"
	}
	return ref, giftcard.PurchaseRefund{
		RefundedTotal: evt.Refund.RefundedTotal,
		Full:          evt.Refund.Full,
	}, ""
}

// handleGiftCardEvent routes a gift-card-tagged webhook event to the
// giftcard service. We dispatch by checkout_session_id when available
// (checkout.* events) and fall back to the payment_intent id otherwise.
func (h *WebhookHandler) handleGiftCardEvent(ctx context.Context, provider string, evt *payment.WebhookEvent, gcID string) {
	if h.giftCardSvc == nil {
		h.logError("webhook: gift card service not wired",
			"event_type", evt.EventType, "gift_card_id", gcID)
		return
	}

	switch evt.EventType {
	case "checkout.completed", "payment.succeeded":
		var (
			card    *giftcard.GiftCard
			flipped bool
			err     error
		)
		if evt.SessionID != "" {
			card, flipped, err = h.giftCardSvc.ActivateByCheckoutSession(ctx, evt.SessionID, evt.ProviderPaymentID)
		} else if evt.ProviderPaymentID != "" {
			card, flipped, err = h.giftCardSvc.ActivateByPaymentIntent(ctx, evt.ProviderPaymentID)
		} else {
			h.logError("webhook: gift card event missing correlation id",
				"gift_card_id", gcID)
			return
		}
		if err != nil {
			h.logError("webhook: gift card activation failed",
				"gift_card_id", gcID, "session_id", evt.SessionID, "err", err)
			return
		}
		if h.logger != nil && card != nil {
			h.logger.Info("webhook: gift card activated",
				"gift_card_id", card.ID, "flipped", flipped)
		}

	case "payment.failed", "checkout.failed", "checkout.expired":
		ref := evt.SessionID
		if ref == "" {
			ref = evt.ProviderPaymentID
		}
		if err := h.giftCardSvc.MarkPurchaseFailed(ctx, ref); err != nil {
			h.logError("webhook: gift card mark failed error",
				"gift_card_id", gcID, "err", err)
		}

	case "refund.succeeded":
		ref, in, reason := giftCardRefundFrom(evt)
		if reason != "" {
			h.logError("webhook: gift card refund event not actionable — card NOT adjusted, full balance still spendable; disable it manually if the refund was real",
				"reason", reason, "gift_card_id", gcID,
				"provider", provider, "event_id", evt.ProviderEventID)
			return
		}
		card, res, err := h.giftCardSvc.RefundPurchase(ctx, ref, in)
		if err != nil {
			h.logError("webhook: gift card purchase-refund failed — refunded value may still be spendable",
				"gift_card_id", gcID, "ref", ref, "err", err)
			return
		}
		if h.logger != nil && card != nil && res != nil {
			h.logger.Info("webhook: gift card purchase refund applied",
				"gift_card_id", card.ID, "applied", res.Applied, "voided", res.Voided,
				"clawed_back", res.Clawback.StringFixed(2),
				"balance_after", res.NewBalance.StringFixed(2),
				"status_after", res.NewStatus)
		}

	default:
		h.logError("webhook: unhandled gift card event type",
			"event_type", evt.EventType, "gift_card_id", gcID)
	}
}

// handlePaymentSucceeded updates the payment transaction and confirms the order.
func (h *WebhookHandler) handlePaymentSucceeded(ctx context.Context, provider string, evt *payment.WebhookEvent) {
	// Update payment_transaction status to "captured". provider_payment_id
	// is the captured refund target — Stripe's refund target is the intent
	// (already persisted at intent creation), but Razorpay/PayPal refund
	// against the captured payment/capture id carried on the event, which
	// was previously discarded here. COALESCE(NULLIF(?, ''), ...) preserves
	// any existing value when the event doesn't carry one (e.g. a retried
	// webhook), instead of clobbering it with empty string.
	if err := h.db.WithContext(ctx).Exec(
		`UPDATE payment_transactions
		    SET status = 'captured',
		        payment_method = ?,
		        provider_payment_id = COALESCE(NULLIF(?, ''), provider_payment_id),
		        updated_at = now()
		  WHERE order_id = ?::uuid AND provider = ?`,
		evt.PaymentMethod, evt.ProviderPaymentID, evt.OrderID, provider,
	).Error; err != nil {
		h.logError("webhook: failed to update payment transaction",
			"order_id", evt.OrderID,
			"err", err)
		return
	}

	// Confirm the order via order.Service.
	if h.orderSvc != nil && evt.OrderID != "" {
		orderID, err := uuid.Parse(evt.OrderID)
		if err != nil {
			h.logError("webhook: invalid order_id in event",
				"order_id", evt.OrderID,
				"err", err)
			return
		}
		_ = h.ConfirmPaid(ctx, orderID, "payment webhook: "+provider)
	}
}

// ConfirmPaid marks an order confirmed and paid, then sends the invoice
// email, awards loyalty points and notifies the merchant. The payment
// webhook and the zero-total checkout both end here. A repeat call is a
// no-op and returns nil; any other failure is logged and returned.
func (h *WebhookHandler) ConfirmPaid(ctx context.Context, orderID uuid.UUID, reason string) error {
	paidStatus := order.PaymentStatusPaid
	if err := h.orderSvc.Confirm(ctx, nil, orderID, &paidStatus, reason); err != nil {
		// Webhooks are at-least-once by contract, and Stripe sends BOTH
		// checkout.session.completed and payment_intent.succeeded for a
		// single payment. The second arrives after the first already
		// confirmed the order, so Confirm refuses it with
		// invalid_transition "confirmed" → "confirmed".
		//
		// That is a duplicate delivery, not a failure: the order is
		// already in exactly the state we wanted. Logging it at ERROR
		// put a scary line in the logs for EVERY successful payment,
		// which is how a real confirm failure would get missed.
		if isNoOpTransition(err) {
			h.logInfo("webhook: order already in target state, ignoring duplicate delivery",
				"order_id", orderID.String(),
				"reason", reason)
			// The first delivery already sent the invoice email and
			// notifications; repeating them gave the buyer two emails.
			return nil
		} else {
			h.logError("webhook: order confirm failed",
				"order_id", orderID.String(),
				"err", err)
			return err
		}
	}

	// Order placed + paid → the buyer's invoice email goes out now.
	// Detached goroutine: an email-provider blip must NOT make the
	// webhook retry, because order.Confirm already committed and a
	// retry would push the order through invalid-transition guards.
	// Same fire-and-forget contract the admin
	// OrdersHandler.dispatchInvoiceEmail uses on the manual-Confirm
	// path. Nil-safe — when the docMailer isn't wired this is a
	// no-op and the order still confirms cleanly.
	if h.docMailer != nil {
		bgwork.Go(func() {
			dctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := h.docMailer.SendInvoice(dctx, orderID); err != nil {
				h.logError("webhook: invoice email dispatch failed",
					"order_id", orderID.String(),
					"err", err)
			}
		})
	}

	// Award loyalty points (idempotent — no-op if already credited or
	// customer not enrolled). Non-fatal: an earn failure must not block
	// the webhook ack.
	if h.loyaltySvc != nil {
		h.awardLoyaltyPoints(ctx, orderID)
	}

	// Emit payment_received notification. Look up tenant/store/order
	// number off the order so the notification is properly scoped and
	// the merchant sees which order was paid. Failures are logged and
	// swallowed — the webhook must not be rejected over notification
	// issues.
	h.emitPaymentReceived(ctx, orderID)
	return nil
}

// emitPaymentReceived fires the payment_received notification for an
// order that just transitioned to paid. Nil-safe when the notifier is
// not wired. All errors are swallowed after logging.
func (h *WebhookHandler) emitPaymentReceived(ctx context.Context, orderID uuid.UUID) {
	if h.notify == nil {
		return
	}
	var row struct {
		TenantID    uuid.UUID  `gorm:"column:tenant_id"`
		StoreID     uuid.UUID  `gorm:"column:store_id"`
		CustomerID  *uuid.UUID `gorm:"column:customer_id"`
		OrderNumber string     `gorm:"column:order_number"`
	}
	if err := h.db.WithContext(ctx).
		Table("orders").
		Select("tenant_id, store_id, customer_id, order_number").
		Where("id = ?", orderID).
		Take(&row).Error; err != nil {
		h.logError("webhook: order lookup for notification failed",
			"order_id", orderID.String(), "err", err)
		return
	}
	msg := "Payment received for order " + row.OrderNumber + "."
	resourceType := "order"
	notification.Emit(ctx, h.notify, h.logger, notification.Notification{
		TenantID:     row.TenantID,
		StoreID:      row.StoreID,
		Type:         notification.TypePaymentReceived,
		Title:        "Payment received",
		Message:      &msg,
		ResourceType: &resourceType,
		ResourceID:   &orderID,
	})

	// Also notify the customer's own bell when the order belongs to a
	// logged-in customer profile (recipient_user_id = customer profile id).
	if row.CustomerID != nil {
		custMsg := "Your payment for order " + row.OrderNumber + " was received — your order is confirmed."
		recipient := row.CustomerID.String()
		notification.EmitToCustomer(ctx, h.notify, h.logger, notification.Notification{
			TenantID:        row.TenantID,
			StoreID:         row.StoreID,
			RecipientUserID: &recipient,
			Type:            notification.TypeOrderPlaced,
			Title:           "Order confirmed",
			Message:         &custMsg,
			ResourceType:    &resourceType,
			ResourceID:      &orderID,
		})
	}
}

// awardLoyaltyPoints looks up the order and credits points on the
// post-discount product value (subtotal − discount_total). Shipping and
// tax are excluded, matching industry convention.
func (h *WebhookHandler) awardLoyaltyPoints(ctx context.Context, orderID uuid.UUID) {
	var row struct {
		TenantID      uuid.UUID       `gorm:"column:tenant_id"`
		StoreID       uuid.UUID       `gorm:"column:store_id"`
		CustomerEmail string          `gorm:"column:customer_email"`
		Subtotal      decimal.Decimal `gorm:"column:subtotal"`
		DiscountTotal decimal.Decimal `gorm:"column:discount_total"`
	}
	err := h.db.WithContext(ctx).
		Table("orders").
		Select("tenant_id, store_id, customer_email, subtotal, discount_total").
		Where("id = ?", orderID).
		Take(&row).Error
	if err != nil {
		h.logError("webhook: order lookup for loyalty failed",
			"order_id", orderID.String(), "err", err)
		return
	}

	earnBase := row.Subtotal.Sub(row.DiscountTotal)
	if earnBase.LessThanOrEqual(decimal.Zero) {
		return
	}

	if err := h.loyaltySvc.AwardPoints(ctx, row.TenantID, row.StoreID, row.CustomerEmail, earnBase, orderID); err != nil {
		h.logError("webhook: loyalty award failed",
			"order_id", orderID.String(), "err", err)
	}
}

// handlePaymentFailed updates the payment transaction status.
func (h *WebhookHandler) handlePaymentFailed(ctx context.Context, provider string, evt *payment.WebhookEvent) {
	if err := h.db.WithContext(ctx).Exec(
		`UPDATE payment_transactions SET status = 'failed', updated_at = now()
		 WHERE order_id = ?::uuid AND provider = ?`,
		evt.OrderID, provider,
	).Error; err != nil {
		h.logError("webhook: failed to update payment transaction on failure",
			"order_id", evt.OrderID,
			"err", err)
	}
}

// handlePaymentProcessing marks an approved payment that is still clearing, so
// the unpaid-order sweep leaves its order alone. No order id means the buyer
// has not approved yet, which is not clearing.
func (h *WebhookHandler) handlePaymentProcessing(ctx context.Context, provider string, evt *payment.WebhookEvent) {
	if evt.OrderID == "" {
		return
	}
	if err := h.db.WithContext(ctx).Exec(
		`UPDATE payment_transactions SET status = 'processing', updated_at = now()
		 WHERE order_id = ?::uuid AND provider = ? AND status NOT IN ('captured', 'failed')`,
		evt.OrderID, provider,
	).Error; err != nil {
		h.logError("webhook: failed to mark payment processing",
			"order_id", evt.OrderID,
			"err", err)
	}
}

// handleRefundSucceeded updates the refund transaction status.
func (h *WebhookHandler) handleRefundSucceeded(ctx context.Context, _ string, evt *payment.WebhookEvent) {
	if err := h.db.WithContext(ctx).Exec(
		`UPDATE refund_transactions SET status = 'succeeded', updated_at = now()
		 WHERE order_id = ?::uuid AND provider_refund_id IS NOT NULL`,
		evt.OrderID,
	).Error; err != nil {
		h.logError("webhook: failed to update refund transaction",
			"order_id", evt.OrderID,
			"err", err)
	}
}

// extractWebhookSignature reads the provider-specific signature header.
func extractWebhookSignature(c *gin.Context, provider string) string {
	switch provider {
	case "stripe":
		return c.GetHeader("Stripe-Signature")
	case "razorpay":
		return c.GetHeader("X-Razorpay-Signature")
	case "paypal":
		return c.GetHeader("PAYPAL-TRANSMISSION-SIG")
	default:
		return c.GetHeader("X-Webhook-Signature")
	}
}

// logInfo emits a structured info log entry. Silently no-ops when logger is nil.
func (h *WebhookHandler) logInfo(msg string, args ...any) {
	if h.logger != nil {
		h.logger.Info(msg, args...)
	}
}

// isNoOpTransition reports whether err is an invalid_transition that was
// refused because the entity is ALREADY in the requested state.
//
// Distinguished from a genuinely wrong transition (say cancelled →
// confirmed) by comparing the structured from/to details rather than
// matching the message, so a reworded error cannot silently turn a real
// failure into an ignored one.
func isNoOpTransition(err error) bool {
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidTransition {
		return false
	}
	from, okFrom := appErr.Details["from"].(string)
	to, okTo := appErr.Details["to"].(string)
	return okFrom && okTo && from == to
}

// logError emits a structured error log entry. Silently no-ops when logger is nil.
func (h *WebhookHandler) logError(msg string, args ...any) {
	if h.logger != nil {
		h.logger.Error(msg, args...)
	}
}

// orderBelongsToStore reports whether orderID is one of storeID's orders. An
// event without an order id (gift cards, some refunds) is not order-scoped.
func (h *WebhookHandler) orderBelongsToStore(ctx context.Context, orderID string, storeID uuid.UUID) bool {
	if orderID == "" {
		return true
	}
	id, err := uuid.Parse(orderID)
	if err != nil {
		return false
	}
	var ok bool
	if err := h.db.WithContext(ctx).Raw(`SELECT EXISTS(SELECT 1 FROM orders WHERE id = ? AND store_id = ?)`, id, storeID).Scan(&ok).Error; err != nil {
		return false
	}
	return ok
}
