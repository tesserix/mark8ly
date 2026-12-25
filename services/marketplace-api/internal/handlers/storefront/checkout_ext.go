// Package storefront — checkout_ext.go: extended checkout endpoint that wraps
// order creation with payment intent, shipping, and tax integration.
// POST /storefront/stores/:storeSlug/checkout (replaces the simple checkout).
//
// This file does NOT modify checkout.go. CheckoutExtHandler is registered
// alongside (or instead of) the original CheckoutHandler in routes.go.
package storefront

import (
	"context"
	"errors"
	"fmt"
	"github.com/mark8ly/marketplace-api/internal/checkoutcore"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/internal/coupon"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/customer"
	"github.com/mark8ly/marketplace-api/internal/delivery"
	"github.com/mark8ly/marketplace-api/internal/discount"
	"github.com/mark8ly/marketplace-api/internal/giftcard"
	"github.com/mark8ly/marketplace-api/internal/loyalty"
	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/payment"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stockhold"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/tax"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// CheckoutExtHandler is the extended storefront checkout that integrates
// payment intent creation, tax calculation, and shipping rate selection.
type CheckoutExtHandler struct {
	managed     *shipping.ManagedCatalog
	db          *gorm.DB
	orderSvc    *order.Service
	couponSvc   *coupon.Service
	giftCardSvc *giftcard.Service     // nil-safe: no-ops when nil
	loyaltySvc  *loyalty.Service      // nil-safe: no-ops when nil
	audit       *audit.Emitter        // optional — nil-safe
	notify      *notification.Service // optional — nil-safe
	stockHolds  *stockhold.Repository // #230 — nil leaves the storefront unenforced
	encryptor   crypto.Encryptor      // decrypts API keys for payment/tax/shipping
	// secretStore, when non-nil, resolves gsm:// references as well as
	// legacy inline ciphertext. Tracks the same pattern as shipments /
	// shipping_rates: the store is preferred, the encryptor remains the
	// fallback so unit tests and inline-mode deployments keep working.
	secretStore carriersecrets.Store
	// stripePlatformKey is the platform's Stripe key, used on sellers'
	// connected accounts. Empty: Connect rows cannot take payment.
	stripePlatformKey string
	logger            *slog.Logger
	// warehouseRepo resolves a carrier config's warehouse_id to the
	// store-level warehouses row, used by calculateTax to source the
	// seller's region for India GST intra/inter-state determination
	// (#484 — this used to read the legacy warehouse_region column
	// directly off shipping_carrier_configs). Stateless, so constructing
	// it here costs nothing, matching the other shipping-adjacent
	// handlers' warehouseRepo field.
	warehouseRepo *warehouse.Repository
	// carrierFactory, when set, substitutes a stub Carrier without
	// standing up a live provider or an HTTPS test server — mirrors
	// (*ShipmentsHandler).WithCarrierFactory in internal/handlers/admin.
	// Production code never sets this.
	carrierFactory func(provider string) (shipping.Carrier, bool)
	// delivery prices own delivery options; nil means a store in own mode
	// has no options to offer.
	delivery *delivery.Service
	// confirmPaid confirms a zero-total order the way a payment webhook
	// would (WebhookHandler.ConfirmPaid). Nil: those orders go to the provider.
	confirmPaid func(ctx context.Context, orderID uuid.UUID, reason string) error
}

// NewCheckoutExtHandler constructs a CheckoutExtHandler.
func NewCheckoutExtHandler(db *gorm.DB, orderSvc *order.Service, couponSvc *coupon.Service, giftCardSvc *giftcard.Service, enc crypto.Encryptor, logger *slog.Logger) *CheckoutExtHandler {
	return &CheckoutExtHandler{db: db, orderSvc: orderSvc, couponSvc: couponSvc, giftCardSvc: giftCardSvc, encryptor: enc, logger: logger, warehouseRepo: warehouse.NewRepository()}
}

// WithAudit attaches an audit emitter so extended storefront checkouts
// emit order.created as system events. Nil-safe.
// WithStockHolds enables stock enforcement (#230). This is the handler
// production uses, so main.go must call it; TestMainWiresStockHoldsIntoCheckout
// asserts that it does.
func (h *CheckoutExtHandler) WithStockHolds(r *stockhold.Repository) *CheckoutExtHandler {
	h.stockHolds = r
	return h
}

func (h *CheckoutExtHandler) WithAudit(e *audit.Emitter) *CheckoutExtHandler {
	h.audit = e
	return h
}

// WithSecretStore wires a carriersecrets.Store so the extended checkout
// resolves gsm:// references and lazily rewrites legacy noop:/aes: rows
// to gsm://. Chainable.
// WithStripePlatformKey sets the platform key for sellers' connected Stripe accounts.
func (h *CheckoutExtHandler) WithStripePlatformKey(k string) *CheckoutExtHandler {
	h.stripePlatformKey = k
	return h
}

func (h *CheckoutExtHandler) WithSecretStore(s carriersecrets.Store) *CheckoutExtHandler {
	h.secretStore = s
	return h
}

// WithNotifier attaches the notification service so extended storefront
// checkouts fire in-app notifications to the merchant. Nil-safe.
func (h *CheckoutExtHandler) WithNotifier(n *notification.Service) *CheckoutExtHandler {
	h.notify = n
	return h
}

// WithDelivery wires the own-delivery options service. Chainable.
func (h *CheckoutExtHandler) WithDelivery(svc *delivery.Service) *CheckoutExtHandler {
	h.delivery = svc
	return h
}

// WithPaidOrderConfirmer wires WebhookHandler.ConfirmPaid so an order the
// gift card or points cover in full is confirmed without the provider.
func (h *CheckoutExtHandler) WithPaidOrderConfirmer(fn func(ctx context.Context, orderID uuid.UUID, reason string) error) *CheckoutExtHandler {
	h.confirmPaid = fn
	return h
}

// WithCarrierFactory lets tests substitute a stub Carrier without
// requiring a live provider or an HTTPS test server. Returns the receiver
// for chaining. Production code never sets this.
func (h *CheckoutExtHandler) WithCarrierFactory(fn func(provider string) (shipping.Carrier, bool)) *CheckoutExtHandler {
	h.carrierFactory = fn
	return h
}

// resolveCred routes a stored credential reference to plaintext. Uses
// the Store when wired (handles both gsm:// and legacy inline refs),
// falling back to the Encryptor path so inline-mode deployments and
// tests that only supply an Encryptor continue to work.
func (h *CheckoutExtHandler) resolveCred(ctx context.Context, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	if h.secretStore != nil {
		return h.secretStore.Get(ctx, ref)
	}
	return h.encryptor.Decrypt(ref)
}

// maybeRewrapPaymentRow lazily migrates a legacy inline reference on a
// payment_gateway_configs row to gsm://. Best-effort — persist failures
// only log; the read already succeeded.
func (h *CheckoutExtHandler) maybeRewrapPaymentRow(ctx context.Context, rowID, tenantID, provider string, cfg paymentGatewayConfigRow, apiKey, secretKey string) {
	if h.secretStore == nil || rowID == "" || tenantID == "" {
		return
	}
	rw, ok := h.secretStore.(carriersecrets.Rewrapper)
	if !ok {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.APIKey, carriersecrets.Scope{
		TenantID: tenantID,
		Domain:   "payment",
		Provider: provider,
		Field:    "api_key",
	}, apiKey); changed {
		if err := h.db.WithContext(ctx).
			Table("payment_gateway_configs").
			Where("id = ?", rowID).
			Update("api_key_encrypted", newRef).Error; err != nil {
			h.logWarn("checkout_ext: rewrap payment api_key persist failed", "id", rowID, "err", err)
		}
	}
	if cfg.SecretKey == "" {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.SecretKey, carriersecrets.Scope{
		TenantID: tenantID,
		Domain:   "payment",
		Provider: provider,
		Field:    "secret_key",
	}, secretKey); changed {
		if err := h.db.WithContext(ctx).
			Table("payment_gateway_configs").
			Where("id = ?", rowID).
			Update("secret_key_encrypted", newRef).Error; err != nil {
			h.logWarn("checkout_ext: rewrap payment secret_key persist failed", "id", rowID, "err", err)
		}
	}
}

// maybeRewrapShippingRow migrates legacy inline refs on a shipping_carrier_configs
// row to gsm://. Mirrors maybeRewrapPaymentRow for the shipping domain.
func (h *CheckoutExtHandler) maybeRewrapShippingRow(ctx context.Context, cfg carrierConfigRow, apiKey, secretKey string) {
	if shipping.IsManagedProvider(cfg.Provider) {
		return
	}
	if h.secretStore == nil || cfg.ID == "" || cfg.TenantID == "" {
		return
	}
	rw, ok := h.secretStore.(carriersecrets.Rewrapper)
	if !ok {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.APIKey, carriersecrets.Scope{
		TenantID: cfg.TenantID,
		Domain:   "shipping",
		Provider: cfg.Provider,
		Field:    "api_key",
	}, apiKey); changed {
		if err := h.db.WithContext(ctx).
			Table("shipping_carrier_configs").
			Where("id = ?", cfg.ID).
			Update("api_key_encrypted", newRef).Error; err != nil {
			h.logWarn("checkout_ext: rewrap shipping api_key persist failed", "id", cfg.ID, "err", err)
		}
	}
	if cfg.SecretKey == "" {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.SecretKey, carriersecrets.Scope{
		TenantID: cfg.TenantID,
		Domain:   "shipping",
		Provider: cfg.Provider,
		Field:    "secret_key",
	}, secretKey); changed {
		if err := h.db.WithContext(ctx).
			Table("shipping_carrier_configs").
			Where("id = ?", cfg.ID).
			Update("secret_key_encrypted", newRef).Error; err != nil {
			h.logWarn("checkout_ext: rewrap shipping secret_key persist failed", "id", cfg.ID, "err", err)
		}
	}
}

// maybeRewrapTaxRow migrates the tax_provider_configs api_key to gsm://.
// Tax configs don't carry a secret_key, so only the api_key field is checked.
func (h *CheckoutExtHandler) maybeRewrapTaxRow(ctx context.Context, cfg *tax.TaxProviderConfig, apiKey string) {
	if h.secretStore == nil || cfg == nil || cfg.ID == uuid.Nil {
		return
	}
	rw, ok := h.secretStore.(carriersecrets.Rewrapper)
	if !ok {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.APIKeyEncrypted, carriersecrets.Scope{
		TenantID: cfg.TenantID.String(),
		Domain:   "tax",
		Provider: cfg.Provider,
		Field:    "api_key",
	}, apiKey); changed {
		if err := h.db.WithContext(ctx).
			Table("tax_provider_configs").
			Where("id = ?", cfg.ID).
			Update("api_key_encrypted", newRef).Error; err != nil {
			h.logWarn("checkout_ext: rewrap tax api_key persist failed", "id", cfg.ID, "err", err)
		}
	}
}

// SetLoyaltyService wires the loyalty service for post-checkout point awards.
func (h *CheckoutExtHandler) SetLoyaltyService(svc *loyalty.Service) {
	h.loyaltySvc = svc
}

// CheckoutExtRequest is the wire body for the extended checkout endpoint.
type CheckoutExtRequest struct {
	IdempotencyKey string  `json:"idempotency_key"  binding:"required"`
	CartSessionID  *string `json:"cart_session_id"`
	// CartToken is the mobile storefront's stand-in for the mk_cart_token
	// cookie (#969): the identity its personalisation uploads were created
	// under, and the one its stock holds are committed against. Ignored
	// when the cookie is present. See cartTokenForCheckout.
	CartToken     *string `json:"cart_token"`
	CustomerEmail string  `json:"customer_email"   binding:"required,email"`
	CustomerName  *string `json:"customer_name"`
	// MarketingOptIn is the unticked-by-default checkout checkbox. Only true
	// is recorded; leaving it unticked never revokes an earlier yes.
	MarketingOptIn  bool                    `json:"marketing_opt_in"`
	Items           []CheckoutItemRequest   `json:"items"            binding:"required,min=1"`
	ShippingAddress CheckoutAddressRequest  `json:"shipping_address" binding:"required"`
	BillingAddress  *CheckoutAddressRequest `json:"billing_address"`
	ShippingService string                  `json:"shipping_service" binding:"required"`
	PaymentProvider string                  `json:"payment_provider" binding:"required"`
	Subtotal        decimal.Decimal         `json:"subtotal"         binding:"required"`
	DiscountTotal   decimal.Decimal         `json:"discount_total"`
	CouponCode      *string                 `json:"coupon_code"`
	GiftCardCode    *string                 `json:"gift_card_code"`
	RedeemPoints    *int                    `json:"redeem_points"`
}

// maxClientAmount is the exclusive bound on any money a client sends: the
// NUMERIC(12,2) columns it lands in top out at 9,999,999,999.99.
var maxClientAmount = decimal.NewFromInt(10_000_000_000)

// saneClientAmounts reports whether every client-supplied decimal is a
// plausible amount. It must run before any comparison or addition: decimal
// rescales to a common exponent, so "1e999999999" pins a CPU for minutes.
// The exponent is checked first because it is free; the bound and the sign
// are then cheap.
func saneClientAmounts(items []CheckoutItemRequest, totals ...decimal.Decimal) bool {
	ok := func(d decimal.Decimal) bool {
		e := d.Exponent()
		return e >= -12 && e <= 12 && d.Sign() >= 0 && d.Round(2).LessThan(maxClientAmount)
	}
	for _, d := range totals {
		if !ok(d) {
			return false
		}
	}
	for _, it := range items {
		if !ok(it.UnitPrice) || !ok(it.LineTotal) || (it.TaxRateOverride != nil && !ok(*it.TaxRateOverride)) {
			return false
		}
	}
	return true
}

// CheckoutExtResponse is the extended checkout response including payment
// token and computed totals.
//
// PaymentRedirectURL is set when the order's payment provider exposes a
// hosted checkout page (Stripe Checkout). The storefront should redirect
// the buyer to that URL instead of opening a JS widget — there is no
// payment_token in that path. PaymentToken is set when the provider uses
// an embedded SDK flow (Razorpay's checkout.js, Stripe Elements).
type CheckoutExtResponse struct {
	OrderID            string          `json:"order_id"`
	OrderNumber        string          `json:"order_number"`
	PaymentToken       string          `json:"payment_token"`
	PaymentRedirectURL string          `json:"payment_redirect_url,omitempty"`
	Provider           string          `json:"provider"`
	TaxTotal           decimal.Decimal `json:"tax_total"`
	TaxInclusive       bool            `json:"tax_inclusive"` // tax_total is inside total, not added
	ShippingTotal      decimal.Decimal `json:"shipping_total"`
	DiscountTotal      decimal.Decimal `json:"discount_total"`
	Total              decimal.Decimal `json:"total"`
	GiftCardApplied    decimal.Decimal `json:"gift_card_applied"`
	CouponCode         *string         `json:"coupon_code,omitempty"`
	LoyaltyDiscount    decimal.Decimal `json:"loyalty_discount,omitempty"`
	PointsRedeemed     int             `json:"points_redeemed,omitempty"`
}

// TaxPreviewRequest is the wire body for the public tax preview endpoint.
// Uses the same item shape as the checkout submit so the storefront can
// reuse its CheckoutItemBody type. shipping_total is optional — when the
// buyer hasn't picked a shipping method yet we treat it as zero (good
// enough for places that don't tax shipping; merchants whose tax rule
// includes shipping will see the breakdown move slightly once a method
// is picked).
type TaxPreviewRequest struct {
	Items           []CheckoutItemRequest  `json:"items"            binding:"required,min=1"`
	ShippingAddress CheckoutAddressRequest `json:"shipping_address" binding:"required"`
	Subtotal        decimal.Decimal        `json:"subtotal"         binding:"required"`
	ShippingTotal   decimal.Decimal        `json:"shipping_total"`
	// DiscountTotal is the coupon and loyalty discount the buyer has applied,
	// so the preview taxes what they will pay, as checkout does (#1127).
	DiscountTotal decimal.Decimal `json:"discount_total"`
}

// TaxPreviewResponse mirrors the totals the buyer cares about pre-submit.
type TaxPreviewResponse struct {
	TaxTotal decimal.Decimal `json:"tax_total"`
	// TaxInclusive: tax_total is already in the prices (VAT/GST countries);
	// show it as "Includes GST", never add it to the total.
	TaxInclusive bool   `json:"tax_inclusive"`
	CurrencyCode string `json:"currency_code"`
}

// TaxPreview handles POST /storefront/stores/:storeSlug/tax-preview.
// Lightweight fork of Checkout that only runs the tax calculation, so
// the cart/checkout UI can show "Tax: $X.XX" the moment the buyer's
// shipping address is filled in instead of leaving them with a "tax
// calculated at checkout" placeholder forever.
func (h *CheckoutExtHandler) TaxPreview(c *gin.Context) {
	storeVal, ok := c.Get("store")
	if !ok {
		respondNotFound(c)
		return
	}
	store, ok := storeVal.(*stores.Store)
	if !ok || store == nil {
		respondNotFound(c)
		return
	}

	var req TaxPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": err.Error(),
		})
		return
	}
	if !saneClientAmounts(req.Items, req.Subtotal, req.ShippingTotal, req.DiscountTotal) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": "an amount is out of range",
		})
		return
	}

	// Reuse Checkout's country-strategy lookup so behavior matches
	// place-order time exactly (including TaxJar US flow).
	var sc country.SupportedCountry
	if err := h.db.WithContext(c.Request.Context()).
		Where("country_code = ? AND is_active = true", store.CountryCode).
		First(&sc).Error; err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "country_not_supported",
			"message": fmt.Sprintf("tax strategy lookup failed for %s", store.CountryCode),
		})
		return
	}

	// Reuse calculateTax — borrow its CheckoutExtRequest shape since the
	// helper only reads Items + Subtotal off it and we have those.
	bridged := CheckoutExtRequest{
		Items:           req.Items,
		ShippingAddress: req.ShippingAddress,
		Subtotal:        req.Subtotal,
	}
	breakdown, err := h.calculateTax(c.Request.Context(), store, &sc, bridged, req.ShippingTotal,
		decimal.Min(req.DiscountTotal, req.Subtotal))
	if err != nil {
		// Don't 500 the buyer's checkout page over a tax-preview hiccup —
		// return zero so the UI can show "Tax: --" rather than a banner.
		h.logWarn("checkout_ext: tax preview failed", "store_id", store.ID, "err", err)
		c.JSON(http.StatusOK, TaxPreviewResponse{
			TaxTotal:     decimal.Zero,
			TaxInclusive: sc.PricesIncludeTax,
			CurrencyCode: store.CurrencyCode,
		})
		return
	}

	c.JSON(http.StatusOK, TaxPreviewResponse{
		TaxTotal:     breakdown.TaxTotal,
		TaxInclusive: breakdown.Inclusive,
		CurrencyCode: store.CurrencyCode,
	})
}

// Checkout handles POST /storefront/stores/:storeSlug/checkout (extended).
//
// Flow:
//  1. Resolve store, validate request
//  2. Calculate shipping rate for the selected service
//  3. Calculate tax via the store's country tax strategy
//  4. Create order via order.Service.Create with computed totals
//  5. Save tax lines
//  6. Create payment intent via the store's payment gateway
//  7. Save payment transaction record
//  8. Return order + payment token to storefront
func (h *CheckoutExtHandler) Checkout(c *gin.Context) {
	storeVal, ok := c.Get("store")
	if !ok {
		respondNotFound(c)
		return
	}
	store, ok := storeVal.(*stores.Store)
	if !ok || store == nil {
		respondNotFound(c)
		return
	}

	storeID, err := uuid.Parse(store.ID)
	if err != nil {
		h.respondErr(c, apperrors.ValidationFailed("store.id", "invalid uuid"))
		return
	}
	tenantID, err := uuid.Parse(store.TenantID)
	if err != nil {
		h.respondErr(c, apperrors.ValidationFailed("store.tenant_id", "invalid uuid"))
		return
	}

	var req CheckoutExtRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.respondErr(c, apperrors.ValidationFailed("body", err.Error()))
		return
	}
	if checkoutEmailBlocked(c.Request.Context(), h.db, storeID, req.CustomerEmail) {
		respondAccountBlocked(c)
		return
	}
	if !saneClientAmounts(req.Items, req.Subtotal, req.DiscountTotal) {
		h.respondErr(c, apperrors.ValidationFailed("body", "an amount is out of range"))
		return
	}

	// Currency must match the store.
	for _, it := range req.Items {
		if !strings.EqualFold(it.CurrencyCode, store.CurrencyCode) {
			h.respondErr(c, apperrors.CurrencyMismatch(it.CurrencyCode, store.CurrencyCode))
			return
		}
	}

	// Delhivery (and every India domestic carrier) rejects shipment
	// creation when the destination has no phone, with a generic
	// serviceable:false remark that hides the real cause. Fail the
	// checkout here with a specific error so the storefront can
	// surface it to the customer before the order is ever persisted.
	if strings.EqualFold(req.ShippingAddress.CountryCode, "IN") {
		phone := ""
		if req.ShippingAddress.Phone != nil {
			phone = strings.TrimSpace(*req.ShippingAddress.Phone)
		}
		if phone == "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, map[string]any{
				"error":   "validation_failed",
				"message": "Phone number is required for shipping to India",
			})
			return
		}
	}

	ctx := c.Request.Context()

	// ── Step 1: Resolve country config ──────────────────────────────────
	var sc country.SupportedCountry
	if err := h.db.WithContext(ctx).
		Where("country_code = ? AND is_active = true", store.CountryCode).
		First(&sc).Error; err != nil {
		h.logWarn("checkout_ext: country lookup failed",
			"country_code", store.CountryCode, "err", err)
		h.respondErr(c, apperrors.ValidationFailed("country", "store country not supported"))
		return
	}

	// ── Reprice every line from the catalog, then recompute the subtotal ──
	//
	// req.Items arrives entirely from the browser, unit_price included. The
	// code that stood here recomputed the subtotal as unit_price * quantity —
	// the CLIENT's price — so it validated the arithmetic and not the amount,
	// and a shopper could POST unit_price: 0.01 and pay a cent for anything.
	// repriceItems overwrites unit_price, line_total and currency_code from
	// product_variants (store-scoped) before any total is derived.
	if err := repriceItems(ctx, checkoutcore.NewDBCatalogPricer(h.db), store.ID, req.Items); err != nil {
		h.logWarn("checkout_ext: repricing failed", "store_id", store.ID, "err", err)
		h.respondErr(c, apperrors.ValidationFailed("items",
			"one or more items are no longer available at the requested price"))
		return
	}

	// Validate what the buyer filled in and add the catalog's deltas to
	// the price repriceItems just set (#967).
	//
	// AFTER repricing, never instead of it: the variant price is the
	// base and this only ever adds. Before the subtotal is derived,
	// because the subtotal has to include the surcharge.
	//
	// The cart token is the one the uploads were created under — the
	// cookie on web, the body field on mobile — and it is the only thing
	// proving an upload belongs to this shopper.
	resolvedPersonalisation, perErr := applyPersonalisation(
		ctx, personalisationResolver{db: h.db}, store.ID, cartTokenForCheckout(c, req.CartToken), req.Items)
	if perErr != nil {
		h.logWarn("checkout_ext: personalisation rejected", "store_id", store.ID, "err", perErr)
		// The reason is the buyer's to see — "The image for "Your photo"
		// is no longer available", "Name is required" — because it is the
		// only thing they can act on. It names no ids.
		//
		// The envelope now also carries line_index, field_key and a
		// machine `problem` code (#966), so the storefront can put the
		// message on the offending cart line and disable THAT line rather
		// than the pay button. An expired upload is the case that matters:
		// uploads are swept at 72h, carts live in localStorage
		// indefinitely, and the buyer has already decided to buy.
		h.respondErr(c, AsPersonalisationError(perErr))
		return
	}

	computedSubtotal := decimal.Zero
	for _, it := range req.Items {
		computedSubtotal = computedSubtotal.Add(it.LineTotal)
	}
	if !computedSubtotal.Equal(req.Subtotal) {
		h.logWarn("checkout_ext: client subtotal mismatch",
			"client", req.Subtotal.String(), "computed", computedSubtotal.String())
		req.Subtotal = computedSubtotal
	}

	// ── H3 fix: Cap discount_total to subtotal ─────────────────────────
	if req.DiscountTotal.GreaterThan(req.Subtotal) {
		h.respondErr(c, apperrors.ValidationFailed("discount_total",
			"discount cannot exceed subtotal"))
		return
	}

	// ── Step 1.5: Coupon preview (for shipping/tax calc) ───────────────
	// We do a lightweight validation here to compute the discount amount
	// for the grand total calculation. The authoritative validate+apply
	// happens atomically inside the order transaction (amendment FIX 1+2).
	var couponDiscount decimal.Decimal
	var appliedCouponCode *string
	var freeShippingCoupon bool
	if req.CouponCode != nil && *req.CouponCode != "" && h.couponSvc != nil {
		validateResult, err := h.couponSvc.Validate(ctx, coupon.ValidateInput{
			TenantID:      tenantID,
			StoreID:       storeID,
			Code:          *req.CouponCode,
			CustomerEmail: req.CustomerEmail,
			Subtotal:      req.Subtotal,
		})
		if err != nil {
			h.respondErr(c, err)
			return
		}
		couponDiscount = validateResult.DiscountAmount
		appliedCouponCode = &validateResult.Code
		freeShippingCoupon = validateResult.FreeShipping
	}

	// ── Step 1.6: Loyalty redemption preview ───────────────────────────
	// Validate the customer can redeem the requested points and compute
	// the currency value (points × points_value, in store currency). The
	// authoritative debit runs inside the order transaction below.
	var loyaltyDiscount decimal.Decimal
	var loyaltyPoints int
	if req.RedeemPoints != nil && *req.RedeemPoints > 0 && h.loyaltySvc != nil {
		program, err := h.loyaltySvc.GetProgram(ctx, storeID)
		if err != nil {
			h.respondErr(c, err)
			return
		}
		if program == nil || !program.IsActive {
			h.respondErr(c, apperrors.ValidationFailed("redeem_points", "loyalty program is not active"))
			return
		}
		if *req.RedeemPoints < program.MinRedeemPoints {
			h.respondErr(c, apperrors.ValidationFailed("redeem_points",
				fmt.Sprintf("minimum redemption is %d points", program.MinRedeemPoints)))
			return
		}
		// Points belong to an account: only its signed-in owner may spend them.
		// The email in the body is typed by whoever is checking out.
		if !signedInAs(c, req.CustomerEmail) {
			h.respondErr(c, apperrors.ValidationFailed("redeem_points", "Sign in to use your points."))
			return
		}
		customer, err := h.loyaltySvc.GetCustomer(ctx, storeID, req.CustomerEmail)
		if err != nil {
			h.respondErr(c, err)
			return
		}
		if customer == nil {
			h.respondErr(c, apperrors.ValidationFailed("redeem_points", "not enrolled in loyalty program"))
			return
		}
		if customer.PointsBalance < *req.RedeemPoints {
			h.respondErr(c, apperrors.ValidationFailed("redeem_points", "insufficient points balance"))
			return
		}
		loyaltyPoints = *req.RedeemPoints
		loyaltyDiscount = decimal.NewFromInt(int64(loyaltyPoints)).Mul(program.PointsValue).Round(2)
	}

	// ── Step 2: Calculate shipping ──────────────────────────────────────
	shippingTotal, shippingPick, err := h.calculateShipping(ctx, store, &sc, req)
	if err != nil {
		// M8 fix: return error instead of silently falling back to zero.
		h.respondErr(c, fmt.Errorf("shipping calculation failed: %w", err))
		return
	}

	// Free shipping coupon override.
	if freeShippingCoupon {
		shippingTotal = decimal.Zero
	}

	// The discount is only what the server validated: the coupon, then
	// loyalty points stacked on top (so post-purchase earn, subtotal −
	// discount_total, excludes the points-paid portion). The client's
	// discount_total is never trusted: anyone could send one equal to the
	// subtotal and pay only shipping.
	effectiveDiscount := couponDiscount
	if loyaltyDiscount.GreaterThan(decimal.Zero) {
		effectiveDiscount = effectiveDiscount.Add(loyaltyDiscount)
	}

	// ── Step 3: Calculate tax ───────────────────────────────────────────
	// On the discounted items (#1127), so the GST on the invoice is the GST
	// in what the buyer paid.
	taxBreakdown, err := h.calculateTax(ctx, store, &sc, req, shippingTotal, effectiveDiscount)
	if err != nil {
		// M8 fix: return error instead of silently falling back to zero.
		h.respondErr(c, fmt.Errorf("tax calculation failed: %w", err))
		return
	}

	// ── Step 4: Create order ────────────────────────────────────────────
	// Where prices include GST/VAT the tax is already in subtotal and
	// shipping, so it is shown, not added (F153).
	grandTotal := req.Subtotal.Add(shippingTotal).Sub(effectiveDiscount)
	if !taxBreakdown.Inclusive {
		grandTotal = grandTotal.Add(taxBreakdown.TaxTotal)
	}

	// ── Step 3.5: Gift card lookup (before tx) ─────────────────────────
	var giftCardApplied decimal.Decimal
	var giftCardID *uuid.UUID
	if req.GiftCardCode != nil && *req.GiftCardCode != "" && h.giftCardSvc != nil {
		gcResult, err := h.giftCardSvc.CheckBalance(ctx, storeID, *req.GiftCardCode)
		if err != nil {
			h.respondErr(c, err)
			return
		}
		// Amendment HIGH FIX 5: debit min(balance, grandTotal).
		debitAmount := grandTotal
		if gcResult.CurrentBalance.LessThan(grandTotal) {
			debitAmount = gcResult.CurrentBalance
		}
		if debitAmount.GreaterThan(decimal.Zero) {
			gcCard, err := h.giftCardSvc.GetByCode(ctx, storeID, *req.GiftCardCode)
			if err != nil {
				h.respondErr(c, err)
				return
			}
			giftCardID = &gcCard.ID
			giftCardApplied = debitAmount
			grandTotal = grandTotal.Sub(debitAmount)
		}
	}

	// Use billing address if provided, otherwise mirror shipping.
	billing := req.ShippingAddress
	if req.BillingAddress != nil {
		billing = *req.BillingAddress
	}

	prefix := storePrefixFromSlug(store.Slug)

	// If the shopper is signed in, OptionalCustomerAuth has attached the
	// customer profile to the gin context. Threading its ID onto the order
	// is what makes /account/orders list the purchase on the customer's
	// side; without it the order is created "anonymous" and only shows up
	// in the admin view.
	var customerID *uuid.UUID
	if profileVal, exists := c.Get(CustomerProfileKey); exists {
		if profile, ok := profileVal.(*customer.CustomerProfile); ok && profile != nil {
			id := profile.ID
			customerID = &id
		}
	}

	// Persist the customer's checkout-time shipping choice so the admin
	// label panel can default to the right carrier+service. Non-empty
	// only — empty strings stay NULL on the order.
	var shippingServicePtr, shippingCarrierPtr *string
	if s := strings.TrimSpace(req.ShippingService); s != "" {
		shippingServicePtr = &s
	}
	if s := strings.TrimSpace(shippingPick.Carrier); s != "" {
		shippingCarrierPtr = &s
	}

	// ── Consumption of the discounts this order is about to be priced at ──
	// The coupon usage increment, the gift-card debit and the loyalty-point
	// redemption all run INSIDE Service.Create's transaction, so the order
	// and the value that paid for it commit together or not at all.
	//
	// 🔴 They used to run in three separate transactions AFTER the order had
	// already committed at the discounted total, each failing with
	// logWarn + respondErr + return and NO compensation — so a gift card that
	// failed to debit left a real, committed order discounted by money the
	// merchant never received. Do not move them back out.
	// #230 — stock is taken in the SAME transaction as the order and the
	// discount consumption below, for the same reason those moved here: a
	// failure must roll the order back entirely rather than leave a
	// committed order whose stock was never taken.
	//
	// This is the handler production actually uses — routes.go prefers the
	// ext handler whenever it is wired — so enforcement living only on the
	// simple CheckoutHandler would have fixed nothing.
	stockLines := stockLinesFromItems(req.Items)
	stockCartToken := cartTokenForCheckout(c, req.CartToken)

	// Built once and referenced by both the Create input and the
	// in-transaction hook: CreateInTx fills in each row's ID, and the
	// hook needs those ids to attach the buyer's answers.
	serviceItems := checkoutToServiceItems(req.Items)
	if err := originalItemImages(ctx, h.db, store.ID, serviceItems); err != nil {
		h.respondErr(c, err)
		return
	}

	consumeDiscounts := func(tx *gorm.DB, o *order.Order) error {
		// Snapshot the answers and claim the uploads, in the SAME
		// transaction as the order. Separately, a crash between them
		// would either charge for personalisation the order does not
		// record, or leave a paid order's artwork for the 72-hour
		// sweeper to destroy.
		refs := make([]orderItemRef, len(serviceItems))
		for i := range serviceItems {
			refs[i] = orderItemRef{ID: serviceItems[i].ID.String()}
		}
		if err := persistPersonalisation(ctx, tx, refs, resolvedPersonalisation); err != nil {
			return err
		}

		if h.stockHolds != nil {
			if err := checkoutcore.CommitStock(ctx, tx, h.stockHolds, stockCartToken, o.ID.String(), storeID.String(), stockLines); err != nil {
				return err
			}
		}
		if appliedCouponCode != nil && h.couponSvc != nil {
			applier := coupon.NewCouponApplier(h.couponSvc, *appliedCouponCode, req.CustomerEmail)
			if _, err := applier.Apply(ctx, tx, discount.ApplyInput{
				TenantID:      tenantID,
				StoreID:       storeID,
				OrderID:       o.ID,
				CustomerEmail: req.CustomerEmail,
				Subtotal:      req.Subtotal,
				CurrencyCode:  store.CurrencyCode,
			}); err != nil {
				h.logWarn("checkout_ext: coupon apply failed, rolling back order",
					"code", *appliedCouponCode, "err", err)
				return err
			}
		}

		if giftCardID != nil && giftCardApplied.GreaterThan(decimal.Zero) && h.giftCardSvc != nil {
			if _, err := h.giftCardSvc.Debit(tx, *giftCardID, giftCardApplied, o.ID, tenantID); err != nil {
				h.logWarn("checkout_ext: gift card debit failed, rolling back order",
					"gift_card_id", giftCardID.String(), "err", err)
				return err
			}
		}

		if loyaltyPoints > 0 && h.loyaltySvc != nil {
			orderID := o.ID
			if _, err := h.loyaltySvc.RedeemPointsTx(ctx, tx, tenantID, storeID, req.CustomerEmail, loyaltyPoints, &orderID); err != nil {
				h.logWarn("checkout_ext: loyalty redeem failed, rolling back order",
					"points", loyaltyPoints, "err", err)
				return err
			}
		}
		return nil
	}

	// Sequence allocation happens inside Service.Create's transaction
	// (C6 fix: atomic with order insert to prevent burned numbers).
	in := order.CreateInput{
		TenantID:               tenantID,
		StoreID:                storeID,
		StorePrefix:            prefix,
		OrderNumberSeq:         0, // allocated inside Create tx
		IdempotencyKey:         req.IdempotencyKey,
		CustomerID:             customerID,
		CustomerEmail:          req.CustomerEmail,
		CustomerName:           req.CustomerName,
		Items:                  serviceItems,
		Shipping:               checkoutToServiceAddress(req.ShippingAddress),
		Billing:                checkoutToServiceAddress(billing),
		Subtotal:               req.Subtotal,
		ShippingTotal:          shippingTotal,
		TaxTotal:               taxBreakdown.TaxTotal,
		TaxInclusive:           taxBreakdown.Inclusive,
		DiscountTotal:          effectiveDiscount,
		GrandTotal:             grandTotal,
		CurrencyCode:           store.CurrencyCode,
		ShippingService:        shippingServicePtr,
		ShippingCarrier:        shippingCarrierPtr,
		ShippingOptionName:     shippingPick.OptionName,
		ShippingOptionEstimate: shippingPick.OptionEstimate,
		WithinTx:               consumeDiscounts,
	}

	result, err := h.orderSvc.Create(ctx, in)
	if err != nil {
		h.respondErr(c, err)
		return
	}

	if !result.Reused {
		h.audit.Emit(c, audit.Event{
			TenantID:       tenantID,
			StoreID:        storeID,
			ForceActorType: audit.ActorSystem,
			Action:         "order.created",
			ResourceType:   "order",
			ResourceID:     result.Order.ID.String(),
			Metadata: map[string]any{
				"order_number":   result.Order.OrderNumber,
				"grand_total":    result.Order.GrandTotal,
				"currency":       result.Order.CurrencyCode,
				"source":         "storefront",
				"customer_email": req.CustomerEmail,
			},
		})
		newOrderMsg := "New order " + result.Order.OrderNumber + " placed."
		newOrderResource := "order"
		notification.Emit(c.Request.Context(), h.notify, h.logger, notification.Notification{
			TenantID:     tenantID,
			StoreID:      storeID,
			Type:         notification.TypeNewOrder,
			Title:        "New order received",
			Message:      &newOrderMsg,
			ResourceType: &newOrderResource,
			ResourceID:   &result.Order.ID,
		})

		// Best-effort low-stock re-check: a sale decrements stock via a DB
		// trigger (see internal/product/models.go), so unlike the admin
		// manual variant-edit PATCH this can't snapshot a pre-write
		// quantity — it re-reads post-sale stock per purchased variant and
		// fires low_stock when this sale is the one that crossed the
		// threshold. Never affects the checkout response either way.
		h.checkLowStockCrossings(ctx, tenantID, storeID, req.Items)
	}

	// Persist the per-jurisdiction tax breakdown (CGST/SGST/IGST for
	// India, VAT line for flat-rate countries, state+county+city splits
	// for TaxJar) so the customer's invoice + receipt PDFs can render
	// the same lines the merchant sees on the audit trail. Best-effort:
	// failures get logged but never fail the checkout — the aggregate
	// tax_total is already on the order.
	if !result.Reused && taxBreakdown != nil && len(taxBreakdown.Lines) > 0 {
		taxRepo := tax.NewRepository()
		if err := taxRepo.SaveTaxLines(ctx, h.db, result.Order.ID, taxBreakdown.Lines); err != nil {
			h.logger.Warn("checkout: failed to persist tax lines",
				"order_id", result.Order.ID, "err", err)
		}
	}

	// If idempotent replay, return the existing order without re-creating
	// payment intents or tax lines.
	if result.Reused {
		c.JSON(http.StatusOK, CheckoutExtResponse{
			OrderID:         result.Order.ID.String(),
			OrderNumber:     result.Order.OrderNumber,
			PaymentToken:    "", // caller should use the original token
			Provider:        req.PaymentProvider,
			TaxTotal:        result.Order.TaxTotal,
			TaxInclusive:    result.Order.TaxInclusive,
			ShippingTotal:   result.Order.ShippingTotal,
			DiscountTotal:   result.Order.DiscountTotal,
			Total:           result.Order.GrandTotal,
			GiftCardApplied: giftCardApplied,
			CouponCode:      appliedCouponCode,
			LoyaltyDiscount: loyaltyDiscount,
			PointsRedeemed:  loyaltyPoints,
		})
		return
	}

	// Steps 4.5 / 4.6 / 4.7 — coupon apply, gift-card debit and loyalty
	// redemption — now run inside Service.Create's transaction via
	// CreateInput.WithinTx (see consumeDiscounts above), so a failure
	// unwinds the order instead of committing an under-charged one.

	// ── Step 5: Save tax lines ──────────────────────────────────────────
	if len(taxBreakdown.Lines) > 0 {
		taxRepo := tax.NewRepository()
		if err := taxRepo.SaveTaxLines(ctx, h.db, result.Order.ID, taxBreakdown.Lines); err != nil {
			h.logWarn("checkout_ext: failed to save tax lines",
				"order_id", result.Order.ID.String(), "err", err)
			// Non-fatal: the order is already created. Tax lines can be
			// recalculated from the order data if needed.
		}
	}

	if req.MarketingOptIn {
		recordMarketingOptIn(ctx, h.db, store.TenantID, store.ID, req.CustomerEmail, h.logger)
	}

	// ── Step 6: Create payment intent / hosted session ────────────────
	// Use the buyer's storefront Origin to build hosted-checkout return
	// URLs. Origin is a browser-set header so it's the right source of
	// truth here even when the request goes through Cloudflare / Istio.
	returnBase := strings.TrimRight(c.GetHeader("Origin"), "/")
	// The shipping address is the only place a phone number is captured at
	// checkout (orders has no phone column), and UPI gateways require one to
	// create an order at all.
	var customerPhone string
	if req.ShippingAddress.Phone != nil {
		customerPhone = strings.TrimSpace(*req.ShippingAddress.Phone)
	}
	var paymentToken, paymentRedirect string
	// F175: nothing left to pay (gift card or points cover it), so confirm
	// here as the payment webhook would and send the buyer to the order
	// page. The total is server-computed (the client's discount_total is
	// ignored), so a zero here is real.
	if grandTotal.IsZero() && h.confirmPaid != nil {
		err = h.confirmPaid(ctx, result.Order.ID, "paid in full by gift card or points")
		if err == nil && returnBase != "" {
			paymentRedirect = fmt.Sprintf("%s/orders/%s?payment=success", returnBase, result.Order.ID.String())
		}
	} else {
		paymentToken, paymentRedirect, err = h.createPaymentIntent(
			ctx, store, req.PaymentProvider, result.Order, grandTotal, returnBase, customerPhone)
	}
	if err != nil {
		h.logWarn("checkout_ext: payment intent creation failed",
			"order_id", result.Order.ID.String(), "err", err)
		// Return the order anyway — the storefront can retry payment.
		c.JSON(http.StatusCreated, CheckoutExtResponse{
			OrderID:         result.Order.ID.String(),
			OrderNumber:     result.Order.OrderNumber,
			PaymentToken:    "",
			Provider:        req.PaymentProvider,
			TaxTotal:        taxBreakdown.TaxTotal,
			TaxInclusive:    taxBreakdown.Inclusive,
			ShippingTotal:   shippingTotal,
			DiscountTotal:   effectiveDiscount,
			Total:           grandTotal,
			GiftCardApplied: giftCardApplied,
			CouponCode:      appliedCouponCode,
			LoyaltyDiscount: loyaltyDiscount,
			PointsRedeemed:  loyaltyPoints,
		})
		return
	}

	// Link abandoned cart if applicable (best-effort, same as checkout.go).
	if req.CartSessionID != nil && *req.CartSessionID != "" {
		if err := h.orderSvc.LinkAbandonedCart(ctx, nil, storeID, *req.CartSessionID, result.Order.ID); err != nil && h.logger != nil {
			h.logger.Warn("checkout_ext: link abandoned cart failed",
				"cart_session_id", *req.CartSessionID,
				"order_id", result.Order.ID.String(),
				"err", err)
		}
	}

	c.JSON(http.StatusCreated, CheckoutExtResponse{
		OrderID:            result.Order.ID.String(),
		OrderNumber:        result.Order.OrderNumber,
		PaymentToken:       paymentToken,
		PaymentRedirectURL: paymentRedirect,
		Provider:           req.PaymentProvider,
		TaxTotal:           taxBreakdown.TaxTotal,
		TaxInclusive:       taxBreakdown.Inclusive,
		ShippingTotal:      shippingTotal,
		DiscountTotal:      effectiveDiscount,
		Total:              grandTotal,
		GiftCardApplied:    giftCardApplied,
		CouponCode:         appliedCouponCode,
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// Internal helpers
// ─────────────────────────────────────────────────────────────────────────────

// variantShipRow is the per-variant weight/dimensions projection used to
// build carrier parcel data — both for the legacy single-origin rate
// request below and for the split-origin path's per-warehouse parcels
// (checkoutItemsToOriginLines).
type variantShipRow struct {
	ID          string
	WeightGrams *int
	LengthCM    *decimal.Decimal
	WidthCM     *decimal.Decimal
	HeightCM    *decimal.Decimal
}

// checkoutItemsToOriginLines adapts checkout request items to
// originLineItem for buildOriginGroups, resolving each item's parcel data
// from shipByVariant the same way the legacy single-origin parcel loop
// below does. Returns errMissingVariantID for any item with a nil or
// empty VariantID — checkout_lowstock.go and stockLinesFromItems treat
// that as a legitimate unstocked/custom line, but #541 requires falling
// back to the single-origin path entirely when it happens, rather than
// guess which warehouse (if any) ships it.
func checkoutItemsToOriginLines(
	items []CheckoutItemRequest,
	shipByVariant map[string]variantShipRow,
	defaultParcelWeightGrams int,
) ([]originLineItem, error) {
	lines := make([]originLineItem, 0, len(items))
	for _, it := range items {
		if it.VariantID == nil || *it.VariantID == "" {
			return nil, errMissingVariantID
		}
		p := shipping.ParcelItem{WeightGrams: parcelWeightGrams(nil, defaultParcelWeightGrams)}
		if vs, ok := shipByVariant[*it.VariantID]; ok {
			p.WeightGrams = parcelWeightGrams(vs.WeightGrams, defaultParcelWeightGrams)
			if vs.LengthCM != nil {
				f, _ := vs.LengthCM.Float64()
				p.LengthCM = f
			}
			if vs.WidthCM != nil {
				f, _ := vs.WidthCM.Float64()
				p.WidthCM = f
			}
			if vs.HeightCM != nil {
				f, _ := vs.HeightCM.Float64()
				p.HeightCM = f
			}
		}
		lines = append(lines, originLineItem{VariantID: *it.VariantID, Quantity: it.Quantity, Parcel: p})
	}
	return lines, nil
}

// shippingChoice is what the order records about the buyer's shipping pick.
type shippingChoice struct {
	Carrier                    string
	OptionName, OptionEstimate *string
}

// Manual prices come from the current store's enabled options. An active
// carrier is independently selectable unless the deployment is manual-only.
func (h *CheckoutExtHandler) calculateShipping(
	ctx context.Context,
	store *stores.Store,
	sc *country.SupportedCountry,
	req CheckoutExtRequest,
) (decimal.Decimal, shippingChoice, error) {
	settings, err := deliverySettings(ctx, h.delivery, store)
	if err != nil {
		return decimal.Zero, shippingChoice{}, err
	}
	optionID, isOwn := cutOwnService(req.ShippingService)
	unavailable := apperrors.ValidationFailed("shipping_service", "this delivery option is not available")
	if isOwn && !strings.EqualFold(store.CountryCode, req.ShippingAddress.CountryCode) && req.ShippingAddress.CountryCode != "" {
		return decimal.Zero, shippingChoice{}, unavailable
	}
	if !isOwn {
		if settings.ManualDelivery || (settings.Mode == ownMode && !strings.HasPrefix(req.ShippingService, "ship:v1:")) {
			return decimal.Zero, shippingChoice{}, unavailable
		}
		price, carrier, err := h.calculateCarrierShipping(ctx, store, sc, req, settings)
		return price, shippingChoice{Carrier: carrier}, err
	}
	if h.delivery == nil {
		return decimal.Zero, shippingChoice{}, unavailable
	}
	opt, err := h.delivery.EnabledOption(ctx, store.ID, optionID)
	var ae *apperrors.Error
	if errors.As(err, &ae) && ae.Code == apperrors.CodeNotFound {
		return decimal.Zero, shippingChoice{}, unavailable
	}
	if err != nil {
		return decimal.Zero, shippingChoice{}, err
	}
	price := opt.Price
	// Same rule as the carrier free_shipping_min: subtotal at or over it, zero = off.
	if reachesFreeShipping(settings.FreeShippingMin, req.Subtotal) {
		price = decimal.Zero
	}
	return price, shippingChoice{Carrier: ownCarrier, OptionName: &opt.Name, OptionEstimate: opt.Estimate}, nil
}

// calculateCarrierShipping resolves the carrier config and gets the rate for the
// selected service. Returns the final price including handling fee plus
// the resolved carrier provider name so the order can persist what the
// customer actually picked (e.g. "shipengine" for an AU store).
func (h *CheckoutExtHandler) calculateCarrierShipping(
	ctx context.Context,
	store *stores.Store,
	sc *country.SupportedCountry,
	req CheckoutExtRequest,
	settings delivery.Settings,
) (decimal.Decimal, string, error) {

	selectedConnection, _, _, selectionErr := shipping.DecodeSelection(req.ShippingService)
	if selectionErr != nil {
		return decimal.Zero, "", selectionErr
	}
	configs, err := loadCarrierConnections(ctx, h.db, h.managed, store.ID)
	if err != nil {
		return decimal.Zero, "", err
	}
	var cfg carrierConfigRow
	found := false
	eligible := []carrierConfigRow{}
	for _, candidate := range configs {
		if candidate.Provider == "easyship" && selectedConnection != "easyship" {
			continue
		}
		if !strings.EqualFold(req.ShippingAddress.CountryCode, store.CountryCode) && candidate.Provider != "easyship" {
			continue
		}
		if eligibleShippingConnection(candidate.Provider, sc.ShippingCarriers) {
			eligible = append(eligible, candidate)
		}
	}
	for _, candidate := range eligible {
		if candidate.Provider == selectedConnection || (selectedConnection == "" && len(eligible) == 1) {
			cfg = candidate
			found = true
			break
		}
	}
	if !found {
		if len(configs) == 0 && len(sc.ShippingCarriers) == 0 && !h.managed.Supports(store.CountryCode) && selectedConnection == "" {
			for _, option := range settings.Options {
				if option.Enabled {
					return decimal.Zero, "", apperrors.ValidationFailed("shipping_service", "select a delivery option")
				}
			}
			return decimal.Zero, "", nil
		}
		return decimal.Zero, "", fmt.Errorf("select an available shipping service")
	}

	if cfg.Provider == "shippit" {
		if cfg.WarehouseID == nil || h.secretStore == nil {
			return decimal.Zero, "", fmt.Errorf("Shippit credential configuration unavailable")
		}
		if err := carriersecrets.ValidateTenantShippingReference(cfg.APIKey, store.TenantID, store.ID, *cfg.WarehouseID); err != nil {
			return decimal.Zero, "", err
		}
	}

	// Resolve API keys before passing to carrier. Routes through the
	// carriersecrets.Store when wired (handles gsm:// + legacy inline),
	// otherwise falls back to the Encryptor-only path.
	apiKey, err := h.resolveCred(carriersecrets.ForShippingAccount(ctx, cfg.Provider, store.TenantID, store.ID), cfg.APIKey)
	if err != nil {
		return decimal.Zero, "", fmt.Errorf("resolve carrier api_key: %w", err)
	}
	var secretKey string
	if cfg.SecretKey != "" {
		secretKey, err = h.resolveCred(ctx, cfg.SecretKey)
		if err != nil {
			return decimal.Zero, "", fmt.Errorf("resolve carrier secret_key: %w", err)
		}
	}

	// Lazy migration: if the stored references are legacy inline and
	// we're on a gcpsm-configured store, rewrite them as gsm://
	// references in the DB.
	h.maybeRewrapShippingRow(ctx, cfg, apiKey, secretKey)

	carrier, err := shipping.NewCarrier(cfg.Provider, apiKey, secretKey, cfg.Mode)
	if err != nil {
		return decimal.Zero, "", fmt.Errorf("carrier init: %w", err)
	}

	// Allow tests to substitute a stub Carrier without a live provider or
	// an HTTPS test server. Nil override → use the resolved production
	// carrier.
	if h.carrierFactory != nil {
		if c2, ok := h.carrierFactory(cfg.Provider); ok {
			carrier = c2
		}
	}

	// Fetch per-variant weight + dims so the carrier rate request gets
	// real numbers. Without this every shipment looks like a 0-gram
	// envelope to ShipEngine, which Australia Post rejects with
	// "weight must be greater than or equal to 0.01 kg".
	variantIDs := make([]string, 0, len(req.Items))
	for _, it := range req.Items {
		if it.VariantID != nil && *it.VariantID != "" {
			variantIDs = append(variantIDs, *it.VariantID)
		}
	}
	shipByVariant := map[string]variantShipRow{}
	if len(variantIDs) > 0 {
		var rows []variantShipRow
		if err := h.db.WithContext(ctx).
			Table("product_variants").
			Select("id", "weight_grams", "length_cm", "width_cm", "height_cm").
			Where("id IN ?", variantIDs).
			Find(&rows).Error; err == nil {
			for _, r := range rows {
				shipByVariant[r.ID] = r
			}
		}
	}

	// Attempt to price this order per fulfilling warehouse (#541), so the
	// amount actually charged matches what GetRates quoted for the same
	// cart. Falls back to the single-origin computation below — unchanged
	// from before #541 — whenever the split cannot be computed; see
	// buildOriginGroups for the exact conditions.
	if lineItems, splitErr := checkoutItemsToOriginLines(req.Items, shipByVariant, cfg.DefaultParcelWeightGrams); splitErr != nil {
		if h.logger != nil {
			h.logger.Warn("checkout: split-origin shipping unavailable, using single origin",
				"store_id", store.ID, "reason", splitErr.Error())
		}
	} else if groups, gErr := buildOriginGroups(ctx, h.db, h.warehouseRepo, store.ID, lineItems); gErr != nil {
		if h.logger != nil {
			h.logger.Warn("checkout: split-origin shipping unavailable, using single origin",
				"store_id", store.ID, "reason", gErr.Error())
		}
	} else if len(groups) > 1 && cfg.Provider == "easyship" {
		return decimal.Zero, "", fmt.Errorf("Easyship requires a single origin")
	} else if len(groups) > 1 {
		toAddr := shipping.Address{
			Line1:       req.ShippingAddress.Line1,
			City:        req.ShippingAddress.City,
			Region:      derefString(req.ShippingAddress.Region),
			PostalCode:  derefString(req.ShippingAddress.PostalCode),
			CountryCode: req.ShippingAddress.CountryCode,
		}
		combined, sErr := quoteSplitOrigins(ctx, carrier, toAddr, store.CurrencyCode, groups)
		if sErr != nil {
			return decimal.Zero, "", fmt.Errorf("carrier.GetRates (split origin): %w", sErr)
		}
		if selectedConnection != "" {
			for i := range combined {
				combined[i].Service = shipping.EncodeSelection(cfg.Provider, combined[i].CarrierID, combined[i].Service)
			}
		}
		if price, ok := selectShippingPrice(combined, req.ShippingService, cfg.HandlingFee, cfg.FreeShippingMin, req.Subtotal, store.CurrencyCode); ok {
			return price, cfg.Provider, nil
		}
		if selectedConnection != "" {
			return decimal.Zero, "", fmt.Errorf("selected service cannot ship every parcel")
		}
		// Empty intersection: no (carrier, service) pair can ship every
		// parcel of this order. Falling through to the single-origin
		// computation below — rather than charging zero — is the safer
		// failure: this order still needs a price, and a same-origin
		// best-effort one beats a free ride.
		if h.logger != nil {
			h.logger.Warn("checkout: split-origin quote had an empty intersection, using single origin",
				"store_id", store.ID)
		}
	}

	parcels := make([]shipping.ParcelItem, 0, len(req.Items))
	for _, it := range req.Items {
		p := shipping.ParcelItem{Quantity: it.Quantity}
		// Always resolved, even when the variant row is missing: a zero
		// weight makes every carrier refuse the whole request, so an
		// order that quoted fine would fail on submit.
		p.WeightGrams = parcelWeightGrams(nil, cfg.DefaultParcelWeightGrams)
		if it.VariantID != nil {
			if vs, ok := shipByVariant[*it.VariantID]; ok {
				p.WeightGrams = parcelWeightGrams(vs.WeightGrams, cfg.DefaultParcelWeightGrams)
				if vs.LengthCM != nil {
					f, _ := vs.LengthCM.Float64()
					p.LengthCM = f
				}
				if vs.WidthCM != nil {
					f, _ := vs.WidthCM.Float64()
					p.WidthCM = f
				}
				if vs.HeightCM != nil {
					f, _ := vs.HeightCM.Float64()
					p.HeightCM = f
				}
			}
		}
		parcels = append(parcels, p)
	}

	if cfg.Provider == "easyship" {
		lines := make([]shipping.EasyshipLine, len(req.Items))
		for i, it := range req.Items {
			lines[i] = shipping.EasyshipLine{VariantID: derefString(it.VariantID), Quantity: it.Quantity}
		}
		parcels, err = shipping.EasyshipParcels(ctx, h.db, store.ID, store.CurrencyCode, cfg.Mode, cfg.DefaultParcelWeightGrams, lines)
		if err != nil {
			return decimal.Zero, "", err
		}
	}
	// #484 removed the legacy-column warehouseAddress() helper — the
	// checkout-time shipping origin now resolves the same way the rates
	// quote does (see (*ShippingRatesHandler).resolveWarehouseAddress):
	// via the store-level warehouses row, or the zero Address when there
	// isn't a linked/resolvable one.
	fromAddr := shipping.Address{}
	if cfg.WarehouseID != nil && h.warehouseRepo != nil {
		if wh, whErr := h.warehouseRepo.ByID(ctx, h.db, *cfg.WarehouseID); whErr == nil {
			fromAddr = shipping.Address{
				Name:        wh.Name,
				Line1:       wh.Line1,
				Line2:       wh.Line2,
				City:        wh.City,
				Region:      wh.Region,
				PostalCode:  wh.PostalCode,
				CountryCode: wh.CountryCode,
				Phone:       wh.Phone,
			}
		} else if h.logger != nil {
			h.logger.Warn("checkout: carrier config's warehouse_id has no matching row",
				"store_id", store.ID, "warehouse_id", *cfg.WarehouseID, "err", whErr)
		}
	}
	rateReq := shipping.RateRequest{
		FromAddress: fromAddr,
		ToAddress: shipping.Address{
			Line1:       req.ShippingAddress.Line1,
			City:        req.ShippingAddress.City,
			Region:      derefString(req.ShippingAddress.Region),
			PostalCode:  derefString(req.ShippingAddress.PostalCode),
			CountryCode: req.ShippingAddress.CountryCode,
		},
		Items:        parcels,
		CurrencyCode: store.CurrencyCode,
	}

	rates, err := carrier.GetRates(ctx, rateReq)
	if err != nil {
		return decimal.Zero, "", fmt.Errorf("carrier.GetRates: %w", err)
	}

	if selectedConnection != "" {
		for i := range rates {
			rates[i].Service = shipping.EncodeSelection(cfg.Provider, rates[i].CarrierID, rates[i].Service)
		}
	}
	if price, ok := selectShippingPrice(rates, req.ShippingService, cfg.HandlingFee, cfg.FreeShippingMin, req.Subtotal, store.CurrencyCode); ok {
		return price, cfg.Provider, nil
	}
	return decimal.Zero, "", fmt.Errorf("selected shipping service is no longer available")

}

// calculateTax resolves the tax strategy for the store's country and
// computes the tax breakdown for the order items. Routes through
// tax.Service.CalculateOrderTax so the validateBreakdown check runs (H10 fix).
func (h *CheckoutExtHandler) calculateTax(
	ctx context.Context,
	store *stores.Store,
	sc *country.SupportedCountry,
	req CheckoutExtRequest,
	shippingTotal decimal.Decimal,
	discount decimal.Decimal,
) (*tax.TaxBreakdown, error) {
	lines := make([]checkoutcore.TaxLine, 0, len(req.Items))
	for _, it := range req.Items {
		lines = append(lines, checkoutcore.TaxLine{
			SKU:             it.SKUSnapshot,
			ProductID:       it.ProductID,
			UnitPrice:       it.UnitPrice,
			Quantity:        it.Quantity,
			TaxCode:         it.TaxCode,
			TaxCategory:     it.TaxCategory,
			TaxRateOverride: it.TaxRateOverride,
		})
	}
	// Tax is on what the buyer pays: the discount comes off the items first.
	items := checkoutcore.DiscountTaxableItems(checkoutcore.TaxableItems(sc, lines), discount)
	return h.QuoteTax(ctx, store, sc, items, tax.Address{
		Line1:       req.ShippingAddress.Line1,
		City:        req.ShippingAddress.City,
		Region:      derefString(req.ShippingAddress.Region),
		PostalCode:  derefString(req.ShippingAddress.PostalCode),
		CountryCode: req.ShippingAddress.CountryCode,
	}, shippingTotal)
}

// QuoteTax computes the tax breakdown for already-built items shipped to
// dest. In-store sales call it with the seller's own address as dest. It owns
// the TaxJar credential and the seller-region lookup so no caller repeats
// them.
func (h *CheckoutExtHandler) QuoteTax(
	ctx context.Context,
	store *stores.Store,
	sc *country.SupportedCountry,
	taxItems []tax.TaxableItem,
	dest tax.Address,
	shippingTotal decimal.Decimal,
) (*tax.TaxBreakdown, error) {
	// Try to get a tax provider config for TaxJar (US stores).
	var taxjarAPIKey, taxjarMode string
	if sc.TaxStrategy == "taxjar" {
		storeUUID, err := uuid.Parse(store.ID)
		if err == nil {
			taxRepo := tax.NewRepository()
			if cfg, err := taxRepo.GetProviderConfig(ctx, h.db, storeUUID); err == nil {
				// Resolve the API key before use. Routes through the
				// carriersecrets.Store when wired and lazily rewrites
				// legacy inline refs to gsm://.
				resolvedKey, resErr := h.resolveCred(ctx, cfg.APIKeyEncrypted)
				if resErr != nil {
					return nil, fmt.Errorf("resolve taxjar api_key: %w", resErr)
				}
				h.maybeRewrapTaxRow(ctx, cfg, resolvedKey)
				taxjarAPIKey = resolvedKey
				taxjarMode = cfg.Mode
			}
		}
		// H9 fix: if TaxJar is the configured strategy but no API key is found,
		// return an error rather than silently computing zero tax.
		if taxjarAPIKey == "" {
			return nil, fmt.Errorf("TaxJar is configured for country %s but no API key found for store %s",
				store.CountryCode, store.ID)
		}
	}

	calc, err := tax.NewCalculator(sc.TaxStrategy, sc.TaxRate, store.CountryCode, sc.PricesIncludeTax, taxjarAPIKey, taxjarMode)
	if err != nil {
		return nil, fmt.Errorf("tax calculator init: %w", err)
	}

	seller := h.sellerAddress(ctx, store)

	// H10 fix: route through tax.Service.CalculateOrderTax instead of
	// calling calc.Calculate directly, so validateBreakdown runs.
	taxSvc := tax.NewService()
	breakdown, err := taxSvc.CalculateOrderTax(
		ctx,
		store.CountryCode,
		seller,
		dest,
		taxItems,
		shippingTotal,
		store.CurrencyCode,
		calc,
	)
	if err != nil {
		return nil, fmt.Errorf("tax calculation: %w", err)
	}

	return breakdown, nil
}

// QuoteCounterTax is QuoteTax for a sale made at the seller's own counter
// or stall: the goods never leave the seller's region, so the destination
// is the seller's address (intra-state for India GST).
func (h *CheckoutExtHandler) QuoteCounterTax(
	ctx context.Context,
	store *stores.Store,
	sc *country.SupportedCountry,
	taxItems []tax.TaxableItem,
) (*tax.TaxBreakdown, error) {
	return h.QuoteTax(ctx, store, sc, taxItems, h.sellerAddress(ctx, store), decimal.Zero)
}

// sellerAddress is the store's own tax origin.
func (h *CheckoutExtHandler) sellerAddress(ctx context.Context, store *stores.Store) tax.Address {
	// C5 fix: the origin comes from the store's warehouse so India GST can
	// tell intra-state from inter-state, and TaxJar (F195) gets the state,
	// ZIP and city it needs to find the store's nexus.
	//
	// #484: the warehouse is the active carrier config's warehouse_id. When
	// that is missing (own courier only, or ShipStation saved without
	// publishing the warehouse), fall back to the store's default warehouse
	// rather than sending no origin. No warehouse at all leaves the origin
	// as just the country, same as before.
	origin := tax.Address{CountryCode: store.CountryCode}
	if h.warehouseRepo == nil {
		return origin
	}
	var cfg carrierConfigRow
	if err := h.db.WithContext(ctx).
		Where("store_id = ? AND is_active = true AND warehouse_id IS NOT NULL", store.ID).
		First(&cfg).Error; err == nil {
		if wh, whErr := h.warehouseRepo.ByID(ctx, h.db, *cfg.WarehouseID); whErr == nil {
			return warehouseOrigin(store, wh)
		} else if h.logger != nil {
			h.logger.Warn("checkout: carrier config's warehouse_id has no matching row",
				"store_id", store.ID, "warehouse_id", *cfg.WarehouseID, "err", whErr)
		}
	}
	if wh, err := h.warehouseRepo.DefaultForStore(ctx, h.db, store.ID); err == nil {
		return warehouseOrigin(store, wh)
	}
	return origin
}

func warehouseOrigin(store *stores.Store, wh warehouse.Warehouse) tax.Address {
	return tax.Address{
		Line1:       wh.Line1,
		City:        wh.City,
		Region:      wh.Region,
		PostalCode:  wh.PostalCode,
		CountryCode: store.CountryCode,
	}
}

// createPaymentIntent provisions the provider-side payment object and
// persists the transaction. Branches on gateway capability:
//
//   - If the gateway implements payment.CheckoutGateway and we know the
//     storefront origin, create a hosted Checkout Session and return its
//     URL as redirectURL. The customer is redirected off-site to pay.
//     Used by Stripe for AU/global stores — there is no storefront-side
//     widget for Stripe, so the only safe path is hosted.
//   - Otherwise fall back to CreateIntent and return the client_token /
//     order_id the storefront's embedded JS SDK uses (Razorpay).
//
// Exactly one of (clientToken, redirectURL) is set on the success path.
func (h *CheckoutExtHandler) createPaymentIntent(
	ctx context.Context,
	store *stores.Store,
	providerName string,
	ord *order.Order,
	amount decimal.Decimal,
	returnBase string,
	customerPhone string,
) (string, string, error) {
	// Look up the payment gateway config for this provider + store.
	var cfg paymentGatewayConfigRow
	if err := h.db.WithContext(ctx).
		Where("store_id = ? AND provider = ? AND is_active = true", store.ID, providerName).
		First(&cfg).Error; err != nil {
		return "", "", fmt.Errorf("no active payment config for %s: %w", providerName, err)
	}

	// Resolve API keys before passing to gateway. Same Store-first /
	// Encryptor-fallback pattern as shipping.
	apiKey, err := h.resolveCred(carriersecrets.ForStripe(ctx, providerName, store.TenantID, store.ID, cfg.Mode, "api_key"), cfg.APIKey)
	if err != nil {
		return "", "", fmt.Errorf("resolve payment api_key: %w", err)
	}
	var secretKey string
	if cfg.SecretKey != "" {
		secretKey, err = h.resolveCred(ctx, cfg.SecretKey)
		if err != nil {
			return "", "", fmt.Errorf("resolve payment secret_key: %w", err)
		}
	}

	// Lazy migration: rewrite legacy inline refs to gsm://.
	h.maybeRewrapPaymentRow(ctx, cfg.ID, cfg.TenantID, providerName, cfg, apiKey, secretKey)

	gateway, err := payment.NewGatewayForConfig(providerName, apiKey, secretKey, cfg.Mode, cfg.StripeAccountID, h.stripePlatformKey)
	if err != nil {
		return "", "", fmt.Errorf("gateway init: %w", err)
	}

	metadata := map[string]string{
		"order_id":     ord.ID.String(),
		"order_number": ord.OrderNumber,
		"store_id":     store.ID,
	}

	// Hosted-checkout path (Stripe). Only taken when the gateway
	// implements CheckoutGateway AND the storefront sent an Origin so
	// we can build absolute return URLs. checkout.session.completed →
	// handlePaymentSucceeded → order.Confirm marks the order paid.
	if cg, ok := gateway.(payment.CheckoutGateway); ok && returnBase != "" {
		successURL := fmt.Sprintf("%s/orders/%s?payment=success", returnBase, ord.ID.String())
		cancelURL := fmt.Sprintf("%s/orders/%s?payment=cancelled", returnBase, ord.ID.String())
		session, err := cg.CreateCheckoutSession(ctx, payment.CreateCheckoutSessionInput{
			ReferenceID:   ord.ID.String(),
			Amount:        amount,
			CurrencyCode:  ord.CurrencyCode,
			CustomerEmail: ord.CustomerEmail,
			Description:   fmt.Sprintf("Order %s", ord.OrderNumber),
			Name:          fmt.Sprintf("Order %s", ord.OrderNumber),
			SuccessURL:    successURL,
			CancelURL:     cancelURL,
			Metadata:      metadata,
		})
		if err != nil {
			return "", "", fmt.Errorf("create checkout session: %w", err)
		}

		txRecord := payment.PaymentTransaction{
			TenantID:         store.TenantID,
			StoreID:          store.ID,
			OrderID:          ord.ID.String(),
			Provider:         providerName,
			ProviderIntentID: session.ID,
			Amount:           amount,
			CurrencyCode:     ord.CurrencyCode,
			Status:           "pending",
		}
		if err := h.db.WithContext(ctx).Create(&txRecord).Error; err != nil {
			return "", "", fmt.Errorf("persist payment transaction: %w", err)
		}
		return "", session.URL, nil
	}

	var customerName string
	if ord.CustomerName != nil {
		customerName = *ord.CustomerName
	}
	intent, err := gateway.CreateIntent(ctx, payment.CreateIntentInput{
		OrderID:       ord.ID.String(),
		Amount:        amount,
		CurrencyCode:  ord.CurrencyCode,
		CustomerEmail: ord.CustomerEmail,
		CustomerName:  customerName,
		CustomerPhone: customerPhone,
		Description:   fmt.Sprintf("Order %s", ord.OrderNumber),
		Metadata:      metadata,
	})
	if err != nil {
		return "", "", fmt.Errorf("create intent: %w", err)
	}

	// Persist payment transaction record.
	txRecord := payment.PaymentTransaction{
		TenantID:         store.TenantID,
		StoreID:          store.ID,
		OrderID:          ord.ID.String(),
		Provider:         providerName,
		ProviderIntentID: intent.ProviderIntentID,
		Amount:           amount,
		CurrencyCode:     ord.CurrencyCode,
		Status:           intent.Status,
	}
	if err := h.db.WithContext(ctx).Create(&txRecord).Error; err != nil {
		return "", "", fmt.Errorf("persist payment transaction: %w", err)
	}

	return intent.ClientToken, "", nil
}

// paymentGatewayConfigRow is a read-only projection of payment_gateway_configs
// for the checkout ext handler. Includes the secret key for gateway init.
// ID + TenantID are loaded so MaybeRewrap can scope the lazy migration
// and we know which row to UPDATE when rewriting a legacy inline reference.
type paymentGatewayConfigRow struct {
	ID        string `gorm:"column:id"`
	TenantID  string `gorm:"column:tenant_id"`
	Provider  string `gorm:"column:provider"`
	APIKey    string `gorm:"column:api_key_encrypted"`
	SecretKey string `gorm:"column:secret_key_encrypted"`
	// StripeAccountID: the seller's connected Stripe account (Connect); the
	// row then has no keys of its own.
	StripeAccountID string `gorm:"column:stripe_account_id"`
	Mode            string `gorm:"column:mode"`
	IsActive        bool   `gorm:"column:is_active"`
}

func (paymentGatewayConfigRow) TableName() string { return "payment_gateway_configs" }

// respondErr mirrors the checkout.go error response pattern.
func (h *CheckoutExtHandler) respondErr(c *gin.Context, err error) {
	// #230 — a sold-out line is a 409 naming the variant, never a 500. It
	// arrives here as an ordinary error from the order transaction, so it
	// must be matched before the apperrors switch or it falls through to
	// internal_error and the shopper is told nothing actionable.
	var oos checkoutcore.OutOfStockError
	if errors.As(err, &oos) {
		c.AbortWithStatusJSON(http.StatusConflict, map[string]any{
			"error":      "out_of_stock",
			"message":    "one or more items are no longer available in the requested quantity",
			"variant_id": oos.VariantID,
		})
		return
	}

	// Amendment LOW FIX 9: use errors.As instead of manual type assertion.
	var ae *apperrors.Error
	if errors.As(err, &ae) {
		switch ae.Code {
		case apperrors.CodeValidationFailed,
			apperrors.CodeCurrencyMismatch,
			apperrors.CodeInvalidTransition,
			apperrors.CodeIdempotencyConflict,
			apperrors.CodeCouponInvalid,
			apperrors.CodeCouponMinPurchaseNotMet:
			c.AbortWithStatusJSON(http.StatusBadRequest, map[string]any{
				"error":   string(ae.Code),
				"message": ae.Message,
			})
			return
		case apperrors.CodeCouponNotFound,
			apperrors.CodeGiftCardNotFound:
			respondNotFound(c)
			return
		case apperrors.CodeGiftCardExpired:
			c.AbortWithStatusJSON(http.StatusGone, map[string]any{
				"error":   string(ae.Code),
				"message": ae.Message,
			})
			return
		case apperrors.CodeInsufficientGiftCardBalance,
			apperrors.CodeGiftCardNotRedeemable:
			c.AbortWithStatusJSON(http.StatusUnprocessableEntity, map[string]any{
				"error":   string(ae.Code),
				"message": ae.Message,
			})
			return
		case apperrors.CodeCouponExpired,
			apperrors.CodeCouponUsageLimitReached:
			c.AbortWithStatusJSON(http.StatusUnprocessableEntity, map[string]any{
				"error":   string(ae.Code),
				"message": ae.Message,
			})
			return
		case apperrors.CodeNotFound:
			respondNotFound(c)
			return
		}
	}
	if h.logger != nil {
		h.logger.Error("checkout_ext: unhandled error", "err", err.Error())
	}
	c.AbortWithStatusJSON(http.StatusInternalServerError, map[string]any{
		"error":   "internal",
		"message": "internal server error",
	})
}

// logWarn emits a warning log. No-ops when logger is nil.
func (h *CheckoutExtHandler) logWarn(msg string, args ...any) {
	if h.logger != nil {
		h.logger.Warn(msg, args...)
	}
}

// derefString safely dereferences a *string, returning "" for nil.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// derefDecimal safely dereferences a *decimal.Decimal, returning zero for nil.
func derefDecimal(d *decimal.Decimal) decimal.Decimal {
	if d == nil {
		return decimal.Zero
	}
	return *d
}

func (h *CheckoutExtHandler) WithManagedShipping(catalog *shipping.ManagedCatalog) *CheckoutExtHandler {
	h.managed = catalog
	return h
}

// signedInAs reports whether the request carries a customer session whose
// email is the given one.
func signedInAs(c *gin.Context, email string) bool {
	pv, ok := c.Get(CustomerProfileKey)
	if !ok {
		return false
	}
	p, _ := pv.(*customer.CustomerProfile)
	return p != nil && email != "" && strings.EqualFold(strings.TrimSpace(p.Email), strings.TrimSpace(email))
}
