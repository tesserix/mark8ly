// Package admin — shipments.go: admin handler for creating and retrieving
// shipments on orders. Mounted under /api/v1/admin/stores/:storeId/orders/:id/shipments.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/delivery"
	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/orderdoc"
	"github.com/mark8ly/marketplace-api/internal/shipmentcancel"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/storeidentity"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
	"github.com/mark8ly/marketplace-api/pkg/bgwork"
)

// ShipmentsHandler bundles dependencies for the admin shipment endpoints.
type ShipmentsHandler struct {
	manualDelivery bool
	db             *gorm.DB
	svc            *shipping.ShippingService
	repo           shipping.Repository
	docMailer      *orderdoc.Service     // optional — nil disables receipt-on-delivery email
	notify         *notification.Service // optional — nil-safe
	// encryptor decrypts carrier_config.api_key_encrypted / secret_key_encrypted
	// before the carrier instance is constructed. The settings handler encrypts
	// on write; if the shipments handler forgets to decrypt on read, Delhivery
	// receives the ciphertext as the bearer token and rejects every request,
	// which is exactly how this flow silently broke before.
	encryptor crypto.Encryptor
	// secretStore, when non-nil, resolves gsm:// references as well as
	// legacy inline ciphertext. When SHIPPING_SECRET_STORE=gcpsm, it also
	// rewrites legacy rows to gsm:// on read via MaybeRewrap so the
	// migration is lazy and zero-downtime.
	secretStore carriersecrets.Store
	// labelMailer sends the shipping-label PDF as an email attachment. Optional —
	// when nil, the email endpoint returns a 503 so the admin can see that
	// label email is not wired in this deployment.
	labelMailer LabelMailer
	// carrierFactory, when non-nil, overrides the normal
	// shipping.NewCarrier() construction inside the sync loop. Lives
	// here (rather than as an argument on runTrackingSync) so tests
	// can attach a fake carrier to a handler the same way production
	// attaches a labelMailer via WithLabelMailer. Nil on production
	// builds — the sync loop goes straight to shipping.NewCarrier.
	// The opaque second arg is the current open-shipment projection;
	// `any` keeps the tuple-struct unexported while still letting
	// cross-package tests register a factory.
	carrierFactory func(provider string, sh any) (shipping.Carrier, bool)
	// canceller resolves + executes the carrier cancel/return action for a
	// shipment (manual button). Nil-safe: the endpoint returns 503 when unwired.
	canceller *shipmentcancel.Executor
	logger    *slog.Logger
	// warehouseRepo resolves a carrier config's warehouse_id (#177, the
	// read half) to the store-level warehouses row. Stateless, so
	// constructing it here — rather than threading it through every
	// caller of NewShipmentsHandler — costs nothing, matching
	// ShippingSettingsHandler's warehouseRepo on the write side.
	warehouseRepo *warehouse.Repository
	// newCarrier overrides shipping.NewCarrier inside Create. Nil on
	// production builds, where Create constructs the carrier directly as
	// before. It exists because label creation cannot otherwise be tested
	// without a live carrier account — and the sync loop's carrierFactory
	// is deliberately scoped to that loop, so overloading it would blur a
	// boundary its own doc comment draws.
	newCarrier func(provider, apiKey, secretKey, mode string) (shipping.Carrier, error)
	// orderSvc, when non-nil, lets createShipmentsPerWarehouse report
	// order.fulfillment_status after shipping a batch of groups: fulfilled
	// when nothing remains unshipped, partial when at least one group
	// still owes a parcel. Nil-safe (skipped) so tests that don't wire an
	// order service keep working — see WithOrderService.
	orderSvc *order.Service
	// delivery resolves own couriers for manual shipments (shipments_manual.go).
	delivery *delivery.Service
}

// NewShipmentsHandler constructs a ShipmentsHandler. docMailer is
// optional; when nil, the receipt email on delivery is skipped.
func NewShipmentsHandler(
	db *gorm.DB,
	svc *shipping.ShippingService,
	repo shipping.Repository,
	docMailer *orderdoc.Service,
	logger *slog.Logger,
) *ShipmentsHandler {
	return &ShipmentsHandler{db: db, svc: svc, repo: repo, docMailer: docMailer, logger: logger, warehouseRepo: warehouse.NewRepository()}
}

// WithNotifier attaches the notification service so delivery events fire
// in-app notifications. Nil-safe.
func (h *ShipmentsHandler) WithNotifier(n *notification.Service) *ShipmentsHandler {
	h.notify = n
	return h
}

// WithEncryptor attaches the envelope encryptor used to decrypt carrier
// config credentials before instantiating the carrier client.
func (h *ShipmentsHandler) WithEncryptor(enc crypto.Encryptor) *ShipmentsHandler {
	h.encryptor = enc
	return h
}

// WithSecretStore attaches the carrier secret Store. When set, read
// paths resolve gsm:// references via GCP SM and automatically
// rewrite legacy noop:/aes: rows to gsm:// references. Chainable.
func (h *ShipmentsHandler) WithSecretStore(s carriersecrets.Store) *ShipmentsHandler {
	h.secretStore = s
	return h
}

// WithLabelMailer attaches a mailer that delivers the label PDF as an
// email attachment. Optional — without it, POST /shipments/:id/label/email
// returns 503.
func (h *ShipmentsHandler) WithLabelMailer(m LabelMailer) *ShipmentsHandler {
	h.labelMailer = m
	return h
}

// WithCanceller wires the shipment-cancel executor for the manual per-shipment
// cancel endpoint. Chainable, nil-safe by omission.
func (h *ShipmentsHandler) WithCanceller(e *shipmentcancel.Executor) *ShipmentsHandler {
	h.canceller = e
	return h
}

// WithOrderService attaches the order service so createShipmentsPerWarehouse
// can report order.fulfillment_status after shipping a batch of groups.
// Optional — without it, this behaviour is skipped (see orderSvc's doc
// comment), matching the single-shipment path, which has never reported
// fulfilment status automatically.
func (h *ShipmentsHandler) WithOrderService(s *order.Service) *ShipmentsHandler {
	h.orderSvc = s
	return h
}

// WithCarrierConstructor overrides shipping.NewCarrier inside Create.
// Test-only: production code never calls this, so Create keeps
// constructing the real carrier via shipping.NewCarrier. Exists because
// Create cannot otherwise be exercised without a live carrier account.
func (h *ShipmentsHandler) WithCarrierConstructor(fn func(provider, apiKey, secretKey, mode string) (shipping.Carrier, error)) *ShipmentsHandler {
	h.newCarrier = fn
	return h
}

// CarrierForStore builds a carrier client for a (store, provider), reusing the
// same credential-resolution path as label creation. Exposed so the
// shipmentcancel executor can resolve a carrier without duplicating decrypt
// logic (wired as its CarrierResolver in main.go).
func (h *ShipmentsHandler) CarrierForStore(ctx context.Context, storeID uuid.UUID, provider string) (shipping.Carrier, error) {
	if h.manualDelivery {
		return nil, errManualDelivery
	}
	provider = strings.ToLower(provider)
	cfg, err := h.repo.GetCarrierConfig(ctx, storeID.String(), provider)
	if err != nil {
		return nil, fmt.Errorf("shipments: carrier config for %q: %w", provider, err)
	}
	apiKey, secretKey, err := h.resolveCarrierCreds(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("shipments: resolve carrier creds: %w", err)
	}
	h.maybeRewrapCarrierCreds(ctx, cfg, apiKey, secretKey)
	return shipping.NewCarrier(provider, apiKey, secretKey, cfg.Mode)
}

// CancelShipment handles POST
// /admin/stores/:storeId/orders/:id/shipments/:shipmentId/cancel — the manual
// "Cancel / return shipment" button. Resolves the current lifecycle state and
// executes the matching carrier action for that one shipment.
func (h *ShipmentsHandler) CancelShipment(c *gin.Context) {
	shipmentID, err := uuid.Parse(c.Param("shipmentId"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("shipmentId", "must be a uuid"), h.logger)
		return
	}
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("id", "must be a uuid"), h.logger)
		return
	}
	if h.canceller == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":   "service_unavailable",
			"message": "Shipment cancellation is not configured.",
		})
		return
	}

	// StoreMiddleware proves :storeId belongs to the caller's tenant and
	// nothing more, so a shipment id from another order — or another
	// tenant's store — has to be rejected here. Every sibling shipment
	// route already does this (see UpdateShipmentStatus); this one did not,
	// and it drives a REAL carrier cancel/RTO, so the omission let any
	// staff user cancel any shipment in the estate by uuid.
	rec, err := h.repo.GetShipmentByID(c.Request.Context(), shipmentID)
	if err != nil {
		RespondErr(c, apperrors.NotFound("shipment"), h.logger)
		return
	}
	if rec.OrderID != orderID || rec.StoreID.String() != c.Param("storeId") {
		RespondErr(c, apperrors.NotFound("shipment"), h.logger)
		return
	}

	outcome, err := h.canceller.CancelShipmentByID(c.Request.Context(), shipmentID)
	if err != nil {
		RespondErr(c, apperrors.NotFound("shipment"), h.logger)
		return
	}
	c.JSON(http.StatusOK, outcome)
}

// decryptCarrierCreds resolves the carrier-config's stored ciphertext
// back to the plaintext API key + secret. When no encryptor is wired
// (legacy / misconfigured), we fall back to the raw column value — that
// preserves behaviour for deployments that never turned on envelope
// encryption, while still letting tests inject a NoopEncryptor.
func (h *ShipmentsHandler) decryptCarrierCreds(cfg *shipping.CarrierConfig) (apiKey, secretKey string, err error) {
	if h.encryptor == nil {
		return cfg.APIKey, cfg.SecretKey, nil
	}
	apiKey, err = h.encryptor.Decrypt(cfg.APIKey)
	if err != nil {
		return "", "", fmt.Errorf("decrypt api_key: %w", err)
	}
	if cfg.SecretKey != "" {
		secretKey, err = h.encryptor.Decrypt(cfg.SecretKey)
		if err != nil {
			return "", "", fmt.Errorf("decrypt secret_key: %w", err)
		}
	}
	return apiKey, secretKey, nil
}

// pickupAddress is the merchant's origin address for a shipment label,
// resolved by resolvePickupAddress. It exists so this file has one shape
// to build shipping.Address / shipping.Warehouse from, regardless of
// whether the data came from the warehouses table or the legacy columns.
type pickupAddress struct {
	Name          string
	Line1         string
	Line2         string
	City          string
	Region        string
	PostalCode    string
	CountryCode   string
	Phone         string
	ContactPerson string
	Email         string
}

// pickupEmailOrBuyerFallback resolves the label's pickup contact email: the
// warehouse's own email when the resolved pickup address has one, falling back to
// the buyer's order email otherwise. The fallback still matters after #483 — a
// pickup resolved from the legacy warehouse_* columns (see resolvePickupAddress)
// has no email at all, since those columns never carried one.
func pickupEmailOrBuyerFallback(pickup pickupAddress, buyerEmail string) string {
	if e := strings.TrimSpace(pickup.Email); e != "" {
		return e
	}
	return buyerEmail
}

// resolvePickupAddress loads cfg's pickup address from the store-level
// warehouses row. #484 (the contract half of #177) removed the legacy
// warehouse_* column fallback: those columns are no longer read anywhere,
// which is what makes dropping them in a later migration safe.
//
// When cfg has no WarehouseID, or WarehouseID points at a row that no
// longer exists (the FK is ON DELETE SET NULL, so this is unlikely but not
// impossible), this returns the zero pickupAddress — the same shape a blank
// legacy address used to produce — so the "warehouse address is not
// configured" check below still fires correctly.
func (h *ShipmentsHandler) resolvePickupAddress(ctx context.Context, cfg *shipping.CarrierConfig) pickupAddress {
	if cfg.WarehouseID == nil {
		return pickupAddress{}
	}
	wh, err := h.warehouseRepo.ByID(ctx, h.db, cfg.WarehouseID.String())
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("shipments: carrier config's warehouse_id has no matching row",
				"store_id", cfg.StoreID.String(), "provider", cfg.Provider,
				"warehouse_id", cfg.WarehouseID.String(), "err", err)
		}
		return pickupAddress{}
	}
	return pickupAddress{
		Name:          shipping.ManagedWarehouseName(cfg.Provider, wh.ID, wh.Name),
		Line1:         wh.Line1,
		Line2:         wh.Line2,
		City:          wh.City,
		Region:        wh.Region,
		PostalCode:    wh.PostalCode,
		CountryCode:   wh.CountryCode,
		Phone:         wh.Phone,
		ContactPerson: wh.ContactPerson,
		Email:         wh.Email,
	}
}

// resolveCarrierCreds is the store-aware sibling of decryptCarrierCreds.
// Uses the carriersecrets.Store when wired (handles both gsm:// and
// legacy inline refs) and falls back to the Encryptor path so
// existing tests and deployments continue to work.
func (h *ShipmentsHandler) resolveCarrierCreds(ctx context.Context, cfg *shipping.CarrierConfig) (apiKey, secretKey string, err error) {
	if cfg.Provider == "shippit" {
		if cfg.WarehouseID == nil || h.secretStore == nil {
			return "", "", errors.New("Shippit credential configuration unavailable")
		}
		if err := carriersecrets.ValidateTenantShippingReference(cfg.APIKey, cfg.TenantID.String(), cfg.StoreID.String(), cfg.WarehouseID.String()); err != nil {
			return "", "", err
		}
	}

	if h.secretStore == nil {
		return h.decryptCarrierCreds(cfg)
	}
	apiKey, err = h.secretStore.Get(carriersecrets.ForShippingAccount(ctx, cfg.Provider, cfg.TenantID.String(), cfg.StoreID.String()), cfg.APIKey)
	if err != nil {
		return "", "", fmt.Errorf("resolve api_key: %w", err)
	}
	if cfg.SecretKey != "" {
		secretKey, err = h.secretStore.Get(ctx, cfg.SecretKey)
		if err != nil {
			return "", "", fmt.Errorf("resolve secret_key: %w", err)
		}
	}
	return apiKey, secretKey, nil
}

// maybeRewrapCarrierCreds lazily migrates legacy inline refs to gsm://.
// Safe to call on every successful resolve — the Store's MaybeRewrap
// is a no-op for refs that are already gsm:// or empty. Any write
// errors are logged and swallowed; the read already succeeded and
// the next call will retry.
func (h *ShipmentsHandler) maybeRewrapCarrierCreds(ctx context.Context, cfg *shipping.CarrierConfig, apiKey, secretKey string) {
	if shipping.IsManagedProvider(cfg.Provider) {
		return
	}
	if h.secretStore == nil {
		return
	}
	rw, ok := h.secretStore.(carriersecrets.Rewrapper)
	if !ok {
		return
	}
	tenantID := cfg.TenantID.String()
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.APIKey, carriersecrets.Scope{
		TenantID: tenantID,
		Domain:   "shipping",
		Provider: cfg.Provider,
		Field:    "api_key",
	}, apiKey); changed {
		if err := h.db.WithContext(ctx).
			Table("shipping_carrier_configs").
			Where("id = ?", cfg.ID).
			Update("api_key_encrypted", newRef).Error; err != nil && h.logger != nil {
			h.logger.Warn("shipments: rewrap api_key persist failed", "id", cfg.ID, "err", err)
		}
	}
	if cfg.SecretKey == "" {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.SecretKey, carriersecrets.Scope{
		TenantID: tenantID,
		Domain:   "shipping",
		Provider: cfg.Provider,
		Field:    "secret_key",
	}, secretKey); changed {
		if err := h.db.WithContext(ctx).
			Table("shipping_carrier_configs").
			Where("id = ?", cfg.ID).
			Update("secret_key_encrypted", newRef).Error; err != nil && h.logger != nil {
			h.logger.Warn("shipments: rewrap secret_key persist failed", "id", cfg.ID, "err", err)
		}
	}
}

// dispatchReceiptEmail fires the receipt email on a detached background
// context. Caller has already verified the shipment transitioned to
// "delivered".
func (h *ShipmentsHandler) dispatchReceiptEmail(orderID uuid.UUID) {
	if h.docMailer == nil {
		return
	}
	bgwork.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := h.docMailer.SendReceipt(ctx, orderID); err != nil {
			h.logger.Warn("orderdoc: receipt email dispatch failed",
				"order_id", orderID, "err", err)
		}
	})
}

// dispatchShipmentDispatchedEmail fires the customer-facing "your
// order has shipped" email on a detached background context. Caller
// has already verified the shipment transitioned to "in_transit".
//
// Idempotent at the DB layer via shipments.dispatched_email_sent_at:
// the first transition to win the atomic UPDATE sends the email; any
// subsequent caller (e.g. carrier webhook arriving after admin marked
// shipped, or vice-versa) sees 0 rows affected and silently skips.
//
// If h.db is nil (test paths), we fall back to firing without the gate
// — tests that need dedup behavior should set up the DB.
func (h *ShipmentsHandler) dispatchShipmentDispatchedEmail(orderID uuid.UUID, rec *shipping.ShipmentRecord) {
	if h.docMailer == nil || rec == nil {
		return
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		res := h.db.WithContext(ctx).
			Table("shipments").
			Where("id = ? AND dispatched_email_sent_at IS NULL", rec.ID).
			Update("dispatched_email_sent_at", time.Now().UTC())
		cancel()
		if res.Error != nil {
			h.logger.Warn("orderdoc: dispatched_email_sent_at gate update failed; firing anyway",
				"order_id", orderID, "shipment_id", rec.ID, "err", res.Error)
		} else if res.RowsAffected == 0 {
			// Another path already sent the email. Skip silently — this
			// is the desired dedup behavior.
			return
		}
	}

	info := orderdoc.ShipmentInfo{
		Carrier:        rec.Carrier,
		TrackingNumber: rec.TrackingNumber,
	}
	if rec.CourierName != nil && *rec.CourierName != "" {
		info.Carrier = *rec.CourierName // own courier: show its name, not "own"
	}
	if rec.TrackingURL != nil {
		info.TrackingURL = *rec.TrackingURL
	}
	if rec.EstimatedDelivery != nil {
		info.EstimatedDelivery = rec.EstimatedDelivery.Format("January 2, 2006")
	}
	bgwork.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := h.docMailer.SendShipmentDispatched(ctx, orderID, info); err != nil {
			h.logger.Warn("orderdoc: shipment-dispatched email failed",
				"order_id", orderID, "err", err)
		}
	})
}

// ─────────────────────────────────────────────────────────────────────────
// DTOs
// ─────────────────────────────────────────────────────────────────────────

// CreateShipmentRequest is the wire body for POST .../orders/:id/shipments.
type CreateShipmentRequest struct {
	Provider string `json:"provider" binding:"required"`
	Service  string `json:"service"  binding:"required"`
}

// ShipmentResponse is the wire shape returned by shipment endpoints.
type ShipmentResponse struct {
	Simulation         bool       `json:"simulation"`
	ID                 string     `json:"id"`
	OrderID            string     `json:"order_id"`
	Provider           string     `json:"provider"`
	ProviderShipmentID string     `json:"provider_shipment_id"`
	TrackingNumber     string     `json:"tracking_number"`
	LabelURL           string     `json:"label_url"`
	Service            string     `json:"service"`
	Status             string     `json:"status"`
	CurrencyCode       string     `json:"currency_code"`
	EstimatedDelivery  *time.Time `json:"estimated_delivery,omitempty"`
	// ShippedAt + DeliveredAt are stamped by the status-transition
	// handler when the shipment moves into the corresponding state.
	// Both omitempty — pending shipments leave them null. DeliveredAt
	// is the canonical "package handed to buyer" timestamp consumed by
	// the receipt PDF; the older proxy was order.updated_at, which
	// drifted whenever any field on the order changed.
	ShippedAt   *time.Time `json:"shipped_at,omitempty"`
	DeliveredAt *time.Time `json:"delivered_at,omitempty"`
	// Pickup scheduling. PickupRequestID is Delhivery's pr_id (or the
	// "already-scheduled" sentinel) and PickupScheduledFor combines
	// the date + slot-start into a single UTC timestamp so the admin
	// UI can render "Pickup: Fri, Apr 21, 14:00" without having to
	// re-derive the slot. Both omitempty — legacy shipments written
	// before the pickup flow shipped leave them null.
	PickupRequestID    string     `json:"pickup_request_id,omitempty"`
	PickupScheduledFor *time.Time `json:"pickup_scheduled_for,omitempty"`
	// Cancel/return outcome recorded when the order was refunded or cancelled.
	// Omitted for the common "none" case so untouched shipments stay clean;
	// present values let the admin show "Cancelled at carrier" / a failure
	// reason to retry.
	CancelAction string    `json:"cancel_action,omitempty"`
	CancelStatus string    `json:"cancel_status,omitempty"`
	CancelReason string    `json:"cancel_reason,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	// PickupWarning is set only on the create response when the label
	// succeeded but auto-scheduling the pickup did not (e.g. wallet
	// balance too low, account limits). Empty for every other case and
	// for list/get reads. The admin surfaces it so a silently-skipped
	// pickup no longer looks like a fully-completed shipment.
	PickupWarning string `json:"pickup_warning,omitempty"`
	// Own-courier shipments only; empty for carrier shipments.
	CourierID   string `json:"courier_id,omitempty"`
	CourierName string `json:"courier_name,omitempty"`
	TrackingURL string `json:"tracking_url,omitempty"`
}

func toShipmentResponse(rec *shipping.ShipmentRecord) ShipmentResponse {
	provider := rec.Provider
	if provider == "" {
		provider = rec.Carrier
	}
	resp := ShipmentResponse{
		Simulation:         shipping.IsSimulatedProvider(provider),
		ID:                 rec.ID.String(),
		OrderID:            rec.OrderID.String(),
		Provider:           provider,
		ProviderShipmentID: rec.ProviderShipmentID,
		TrackingNumber:     rec.TrackingNumber,
		LabelURL:           rec.LabelURL,
		Service:            rec.Service,
		Status:             rec.Status,
		CurrencyCode:       rec.CurrencyCode,
		EstimatedDelivery:  rec.EstimatedDelivery,
		ShippedAt:          rec.ShippedAt,
		DeliveredAt:        rec.DeliveredAt,
		PickupRequestID:    rec.PickupRequestID,
		PickupScheduledFor: rec.PickupScheduledFor,
		CancelAction:       omitNone(rec.CancelAction),
		CancelStatus:       omitNone(rec.CancelStatus),
		CancelReason:       rec.CancelReason,
		CreatedAt:          rec.CreatedAt,
		CourierName:        derefStringPtr(rec.CourierName),
		TrackingURL:        derefStringPtr(rec.TrackingURL),
	}
	if rec.CourierID != nil {
		resp.CourierID = rec.CourierID.String()
	}
	if provider == "shippit" {
		resp.TrackingURL = shipping.ShippitTrackingURL(rec.TrackingNumber)
	}
	return resp
}

// omitNone returns "" for the sentinel "none" so the cancel_* fields drop out
// of the JSON for shipments that never had a cancel/return attempted.
func omitNone(s string) string {
	if s == "none" {
		return ""
	}
	return s
}

// ─────────────────────────────────────────────────────────────────────────
// Handlers
// ─────────────────────────────────────────────────────────────────────────

// Create handles POST /admin/stores/:storeId/orders/:id/shipments.
func (h *ShipmentsHandler) Create(c *gin.Context) {
	if automatedDeliveryDisabled(c, h.manualDelivery) {
		return
	}
	ctx := c.Request.Context()
	storeID := c.Param("storeId")
	tenantID := c.GetString("tenant_id")

	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("id", "must be a uuid"), h.logger)
		return
	}

	var req CreateShipmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", err.Error()), h.logger)
		return
	}

	// Load the order to get destination address + items + currency.
	var o order.Order
	if err := h.db.WithContext(ctx).
		Where("id = ? AND store_id = ? AND tenant_id = ? AND deleted_at IS NULL", orderID, storeID, tenantID).
		First(&o).Error; err != nil {
		RespondErr(c, apperrors.NotFound("order"), h.logger)
		return
	}

	if !canCreateShipment(o) {
		respondConflict(c, errNotShippable)
		return
	}

	// Load shipping address.
	var shippingAddr order.OrderAddress
	if err := h.db.WithContext(ctx).
		Where("order_id = ? AND kind = ?", orderID, "shipping").
		First(&shippingAddr).Error; err != nil {
		RespondErr(c, apperrors.ValidationFailed("order", "order has no shipping address"), h.logger)
		return
	}

	// Load order items for parcel info.
	var items []order.OrderItem
	if err := h.db.WithContext(ctx).
		Where("order_id = ?", orderID).
		Find(&items).Error; err != nil {
		RespondErr(c, fmt.Errorf("shipments: load order items: %w", err), h.logger)
		return
	}

	// Load carrier config for credentials + warehouse address.
	provider := strings.ToLower(req.Provider)
	if shipping.AdapterProvider(provider) == "shiprocket" && (o.PaymentStatus != "paid" || o.CurrencyCode != "INR" || shippingAddr.CountryCode != "IN") {
		RespondErr(c, apperrors.ValidationFailed("order", "Shiprocket requires a paid domestic INR order."), h.logger)
		return
	}
	selectedConnection, _, _, selectionErr := shipping.DecodeSelection(req.Service)
	if selectionErr != nil || (selectedConnection != "" && selectedConnection != provider) {
		RespondErr(c, apperrors.ValidationFailed("service", "The service belongs to a different shipping connection."), h.logger)
		return
	}

	carrierCfg, err := h.repo.GetCarrierConfig(ctx, storeID, provider)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipments: carrier config not found",
				"store_id", storeID, "provider", provider, "err", err)
		}
		RespondErr(c, apperrors.ValidationFailed("provider",
			fmt.Sprintf("no active carrier config for %q. Configure it under Settings → Shipping.", provider)), h.logger)
		return
	}

	// Routing is a three-state decision, not two. Conflating "no
	// allocations at all" with "every allocation already shipped" into a
	// single len(groups)==0 check would route a re-POST on a fully-shipped
	// order into createSingleShipment, which ignores order_allocations
	// entirely and would buy a second, real, un-cancellable label for
	// goods that already shipped.
	totalAllocations, err := h.totalAllocationsForOrder(ctx, orderID)
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}

	// An order with NO allocations at all — every order placed before
	// allocation shipped, and every order on a store with no warehouse —
	// takes the single-shipment path below, unchanged. That is not a
	// fallback for tidiness: order_allocations is empty in production
	// today (#177 PR 3 only just started writing it), so this IS the only
	// path currently executing for a real order.
	if totalAllocations == 0 {
		h.createSingleShipment(c, ctx, orderID, storeID, tenantID, o, shippingAddr, items, provider, req, carrierCfg)
		return
	}

	groups, err := h.unshippedAllocationGroups(ctx, orderID)
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}

	// Allocations exist but every one is already stamped with a
	// shipment_id: this order is fully shipped and a re-POST is a no-op,
	// not a request for another shipment.
	if len(groups) == 0 {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error":   "already_shipped",
			"message": "every allocation for this order already has a shipment; nothing to create",
		})
		return
	}

	h.createShipmentsPerWarehouse(c, ctx, orderID, storeID, tenantID, o, shippingAddr, items, provider, req, carrierCfg, groups)
}

// totalAllocationsForOrder counts every order_allocations row for orderID,
// shipped or not. Distinct from unshippedAllocationGroups's count: this is
// what tells Create() whether the order has ANY allocations at all (the
// legacy no-allocations path) versus allocations that are all already
// shipped (a no-op re-POST, not a fresh single-shipment order).
func (h *ShipmentsHandler) totalAllocationsForOrder(ctx context.Context, orderID uuid.UUID) (int64, error) {
	var total int64
	if err := h.db.WithContext(ctx).
		Table("order_allocations").
		Where("order_id = ?", orderID).
		Count(&total).Error; err != nil {
		return 0, fmt.Errorf("shipments: count allocations: %w", err)
	}
	return total, nil
}

// allocationGroup is one warehouse's still-unshipped share of an order:
// the order items it must ship, and the quantity of each — which can be
// less than the order item's own Quantity when a line is split across
// warehouses.
type allocationGroup struct {
	WarehouseID string
	ItemIDs     []string
	Quantities  map[string]int
}

// unshippedAllocationGroups folds order_allocations into one group per
// warehouse still owing this order a parcel. Ordering by warehouse_id
// makes the parcel sequence deterministic — two runs on the same order
// (e.g. a retry after a partial carrier failure) must walk the remaining
// groups in the same order. A group whose allocations already carry a
// shipment_id is excluded entirely — its parcel already shipped.
func (h *ShipmentsHandler) unshippedAllocationGroups(ctx context.Context, orderID uuid.UUID) ([]allocationGroup, error) {
	type allocRow struct {
		WarehouseID string
		OrderItemID string
		Quantity    int
	}
	var rows []allocRow
	if err := h.db.WithContext(ctx).
		Table("order_allocations").
		Select("warehouse_id", "order_item_id", "quantity").
		Where("order_id = ? AND shipment_id IS NULL", orderID).
		Order("warehouse_id, order_item_id").
		Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("shipments: load allocation groups: %w", err)
	}

	groups := make([]allocationGroup, 0, len(rows))
	indexByWarehouse := make(map[string]int, len(rows))
	for _, r := range rows {
		idx, ok := indexByWarehouse[r.WarehouseID]
		if !ok {
			idx = len(groups)
			indexByWarehouse[r.WarehouseID] = idx
			groups = append(groups, allocationGroup{
				WarehouseID: r.WarehouseID,
				Quantities:  map[string]int{},
			})
		}
		groups[idx].ItemIDs = append(groups[idx].ItemIDs, r.OrderItemID)
		groups[idx].Quantities[r.OrderItemID] += r.Quantity
	}
	return groups, nil
}

// createSingleShipment is the production path today: an order with no
// unshipped allocation groups gets exactly one shipment, pickup resolved
// from the carrier config's warehouse — identical to CreateShipment's
// behavior before #177 PR 4b. Moved out of Create() verbatim (the carrier
// construction line is the one sanctioned change — see WithCarrierConstructor)
// so this path is provably unchanged by the grouping work in
// createShipmentsPerWarehouse.
func (h *ShipmentsHandler) createSingleShipment(
	c *gin.Context,
	ctx context.Context,
	orderID uuid.UUID,
	storeID string,
	tenantID string,
	o order.Order,
	shippingAddr order.OrderAddress,
	items []order.OrderItem,
	provider string,
	req CreateShipmentRequest,
	carrierCfg *shipping.CarrierConfig,
) {
	// Resolve the pickup address from the store-level warehouses row
	// (#484, the contract half). No legacy-column fallback anymore — see
	// resolvePickupAddress.
	pickup := h.resolvePickupAddress(ctx, carrierCfg)

	// Validate warehouse address is configured.
	if pickup.Line1 == "" || pickup.City == "" || pickup.CountryCode == "" {
		RespondErr(c, apperrors.ValidationFailed("provider",
			"warehouse address is not configured for this carrier"), h.logger)
		return
	}

	// Decrypt credentials before instantiating the carrier. The admin
	// settings handler stores api_key_encrypted / secret_key_encrypted via
	// the envelope encryptor; passing the ciphertext straight through would
	// land in the carrier as "Authorization: Token <ciphertext>" and every
	// request would fail auth — which is how the Delhivery dashboard was
	// showing zero orders despite this endpoint reporting success.
	apiKey, secretKey, err := h.resolveCarrierCreds(ctx, carrierCfg)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipments: resolve carrier creds",
				"store_id", storeID, "provider", provider, "err", err)
		}
		RespondErr(c, fmt.Errorf("shipments: %w", err), h.logger)
		return
	}
	h.maybeRewrapCarrierCreds(ctx, carrierCfg, apiKey, secretKey)

	// Create the carrier instance. construct is shipping.NewCarrier on
	// production builds; tests override it via WithCarrierConstructor
	// since label creation cannot otherwise be exercised without a live
	// carrier account.
	construct := func(provider, apiKey, secretKey, mode string) (shipping.Carrier, error) {
		return shipping.NewCarrier(provider, apiKey, secretKey, mode)
	}
	if h.newCarrier != nil {
		construct = h.newCarrier
	}
	carrier, err := construct(provider, apiKey, secretKey, carrierCfg.Mode)
	if shippit, ok := carrier.(*shipping.ShippitCarrier); ok {
		shippit.WithJournal(h.db, *carrierCfg)
	}
	if err != nil {
		RespondErr(c, fmt.Errorf("shipments: create carrier: %w", err), h.logger)
		return
	}

	fromAddress, toAddress, parcelItems := h.shipmentDetails(ctx, pickup, o, shippingAddr, items)
	// Carriers declare the parcel's value from these (Delhivery's total_amount,
	// Shiprocket's order items); without them a label says ₹0.
	for i := range parcelItems {
		parcelItems[i].DeclaredUnitPrice = items[i].UnitPrice.StringFixed(2)
	}
	// Call the carrier to create shipment.
	carrierRef := h.carrierOrderRef(ctx, provider, orderID, 0)
	shipment, err := h.svc.CreateShipment(
		ctx,
		carrierRef,
		o.OrderNumber,
		fromAddress,
		toAddress,
		parcelItems,
		req.Service,
		o.CurrencyCode,
		carrier,
	)
	// Self-heal: Delhivery rejects a label when its pickup location isn't
	// registered on the carrier's side. The admin save is supposed to
	// register it, but that sync is best-effort and can silently fail
	// (it did in prod: warehouse saved locally, never reached Delhivery).
	// Rather than dead-end the merchant, register the warehouse on demand
	// and retry the shipment once.
	var whErr *shipping.WarehouseNotRegisteredError
	if errors.As(err, &whErr) {
		if syncer, ok := carrier.(shipping.WarehouseSyncer); ok {
			whEmail := pickupEmailOrBuyerFallback(pickup, o.CustomerEmail)
			wh := shipping.Warehouse{
				Name:        pickup.Name,
				Phone:       pickup.Phone,
				Email:       whEmail,
				Address:     strings.TrimSpace(pickup.Line1 + " " + pickup.Line2),
				City:        pickup.City,
				PinCode:     pickup.PostalCode,
				CountryCode: pickup.CountryCode,
				Region:      pickup.Region,
				// ContactPerson is Delhivery clientwarehouse registration's
				// own requirement (#177's root cause: it had no home on the
				// legacy columns at all, so registration failed with
				// "ClientWarehouse matching query does not exist"). Only
				// populated when the resolved pickup came from the
				// warehouses row — the legacy fallback leaves it empty,
				// same as before this change.
				ContactPerson: pickup.ContactPerson,
			}
			if regErr := syncer.UpsertWarehouse(ctx, wh); regErr != nil {
				// Registration itself failed — that's the real blocker, so
				// surface it instead of the downstream "not registered".
				if h.logger != nil {
					h.logger.Error("shipments: warehouse auto-register failed",
						"order_id", orderID.String(), "provider", provider,
						"warehouse", pickup.Name, "err", regErr.Error())
				}
				c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
					"error":   "warehouse_register_failed",
					"message": "Couldn't register your pickup location with " + provider + ": " + regErr.Error(),
				})
				return
			}
			if h.logger != nil {
				h.logger.Info("shipments: warehouse auto-registered, retrying label",
					"order_id", orderID.String(), "provider", provider,
					"warehouse", pickup.Name)
			}
			shipment, err = h.svc.CreateShipment(
				ctx, carrierRef, o.OrderNumber, fromAddress, toAddress,
				parcelItems, req.Service, o.CurrencyCode, carrier,
			)
		}
	}

	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipments: carrier create failed",
				"order_id", orderID.String(),
				"provider", provider,
				"service", req.Service,
				"error_class", safeCarrierFailure(err), "cause", carrierFailureCause(provider, err))
		}
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
			"error":   "carrier_create_failed",
			"message": safeCarrierFailure(err),
		})
		return
	}

	// Persist the shipment record.
	storeUUID, _ := uuid.Parse(storeID)
	tenantUUID, _ := uuid.Parse(tenantID)

	// ship_from and ship_to are NOT NULL JSONB on the migration-defined
	// shipments table. Build them from the warehouse + customer address
	// we already loaded.
	fromJSON, _ := json.Marshal(map[string]any{
		"name":         pickup.Name,
		"line1":        pickup.Line1,
		"line2":        pickup.Line2,
		"city":         pickup.City,
		"region":       pickup.Region,
		"postal_code":  pickup.PostalCode,
		"country_code": pickup.CountryCode,
		"phone":        pickup.Phone,
	})
	toJSON, _ := json.Marshal(map[string]any{
		"name":         shippingAddr.Name,
		"line1":        shippingAddr.Line1,
		"line2":        derefStringPtr(shippingAddr.Line2),
		"city":         shippingAddr.City,
		"region":       derefStringPtr(shippingAddr.Region),
		"postal_code":  derefStringPtr(shippingAddr.PostalCode),
		"country_code": shippingAddr.CountryCode,
		"phone":        derefStringPtr(shippingAddr.Phone),
	})

	rec := &shipping.ShipmentRecord{
		TenantID:          tenantUUID,
		StoreID:           storeUUID,
		OrderID:           orderID,
		Carrier:           provider,
		TrackingNumber:    shipment.TrackingNumber,
		LabelURL:          shipment.LabelURL,
		Status:            "pending",
		ShipFrom:          datatypes.JSON(fromJSON),
		ShipTo:            datatypes.JSON(toJSON),
		CurrencyCode:      o.CurrencyCode,
		EstimatedDelivery: shipment.EstimatedDelivery,
		// Response-only fields — not persisted, but carried so the wire
		// DTO can surface them.
		Provider:           provider,
		ProviderShipmentID: shipment.ProviderShipmentID,
		Service:            shipment.Service,
	}

	if err := h.repo.CreateShipment(ctx, rec); err != nil {
		RespondErr(c, fmt.Errorf("shipments: persist record: %w", err), h.logger)
		return
	}

	// Some carriers (Delhivery) gate the label PDF behind an Authorization
	// header, so the browser can't deep-link directly to the provider's
	// packing-slip URL. We expose a stable admin endpoint that proxies the
	// fetch through this service and persist that as the canonical
	// label_url. Carriers that already returned a public LabelURL from
	// CreateShipment keep theirs.
	if rec.LabelURL == "" {
		if _, ok := carrier.(shipping.LabelFetcher); ok {
			rec.LabelURL = fmt.Sprintf("/api/v1/admin/stores/%s/orders/%s/shipments/%s/label",
				storeID, orderID.String(), rec.ID.String())
			if err := h.db.WithContext(ctx).
				Table("shipments").
				Where("id = ?", rec.ID).
				Update("label_url", rec.LabelURL).Error; err != nil && h.logger != nil {
				h.logger.Warn("shipments: persist label_url failed",
					"shipment_id", rec.ID, "err", err)
			}
		}
	}

	// Auto-schedule a Delhivery pickup so the waybill doesn't sit at
	// "Manifested" waiting for the merchant to click "Add to Pickup"
	// on one.delhivery.com. Only runs when the carrier implements
	// PickupScheduler AND the carrier-config has the master toggle
	// on. Failures here are deliberately non-fatal — the shipment
	// row is already committed and the merchant can retry via the
	// manual reschedule endpoint. Runs before the timeline event so
	// a successful pickup shows up on the same render cycle.
	var pickupWarning string
	if carrierCfg.AutoSchedulePickup {
		if ps, ok := carrier.(shipping.PickupScheduler); ok {
			pickupWarning = h.tryAutoSchedulePickup(ctx, rec, ps, carrierCfg, pickup.Name)
		}
	}

	// Timeline event — customer order-detail page reads order_events to
	// render the tracking feed. Failures here only log; the shipment
	// still persisted successfully.
	h.appendShipmentEvent(ctx, orderID, rec, order.EventKindShipmentCreated,
		"Shipping label created — package will be picked up shortly.")

	resp := toShipmentResponse(rec)
	resp.PickupWarning = pickupWarning
	c.JSON(http.StatusCreated, resp)
}

// createShipmentsPerWarehouse is #177 PR 4b: one shipment per warehouse
// group still owing this order a parcel. Each group resolves its OWN
// pickup address (not the carrier config's), ships only the order items
// (and quantities) that group allocated, and stamps its allocation rows
// with the resulting shipment's id so a retry doesn't re-ship it.
//
// A carrier failure part-way through does not undo earlier parcels: each
// shipment is persisted as soon as its carrier call succeeds, so a failed
// group leaves its allocations with shipment_id still NULL — exactly the
// set a retry needs to pick up.
func (h *ShipmentsHandler) createShipmentsPerWarehouse(
	c *gin.Context,
	ctx context.Context,
	orderID uuid.UUID,
	storeID string,
	tenantID string,
	o order.Order,
	shippingAddr order.OrderAddress,
	items []order.OrderItem,
	provider string,
	req CreateShipmentRequest,
	carrierCfg *shipping.CarrierConfig,
	groups []allocationGroup,
) {
	// Decrypt credentials once — every group ships through the same
	// carrier account, only the pickup address and parcel contents vary.
	apiKey, secretKey, err := h.resolveCarrierCreds(ctx, carrierCfg)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipments: resolve carrier creds",
				"store_id", storeID, "provider", provider, "err", err)
		}
		RespondErr(c, fmt.Errorf("shipments: %w", err), h.logger)
		return
	}
	h.maybeRewrapCarrierCreds(ctx, carrierCfg, apiKey, secretKey)

	construct := func(provider, apiKey, secretKey, mode string) (shipping.Carrier, error) {
		return shipping.NewCarrier(provider, apiKey, secretKey, mode)
	}
	if h.newCarrier != nil {
		construct = h.newCarrier
	}
	carrier, err := construct(provider, apiKey, secretKey, carrierCfg.Mode)
	if shippit, ok := carrier.(*shipping.ShippitCarrier); ok {
		shippit.WithJournal(h.db, *carrierCfg)
	}
	if err != nil {
		RespondErr(c, fmt.Errorf("shipments: create carrier: %w", err), h.logger)
		return
	}

	// Destination address is the same for every parcel on this order.
	toAddress := shipping.Address{
		Name:        shippingAddr.Name,
		Line1:       shippingAddr.Line1,
		City:        shippingAddr.City,
		CountryCode: shippingAddr.CountryCode,
		Email:       o.CustomerEmail,
	}
	if shippingAddr.Line2 != nil {
		toAddress.Line2 = *shippingAddr.Line2
	}
	if shippingAddr.Region != nil {
		toAddress.Region = *shippingAddr.Region
	}
	if shippingAddr.PostalCode != nil {
		toAddress.PostalCode = *shippingAddr.PostalCode
	}
	if shippingAddr.Phone != nil {
		toAddress.Phone = *shippingAddr.Phone
	}

	toJSON, _ := json.Marshal(map[string]any{
		"name":         shippingAddr.Name,
		"line1":        shippingAddr.Line1,
		"line2":        derefStringPtr(shippingAddr.Line2),
		"city":         shippingAddr.City,
		"region":       derefStringPtr(shippingAddr.Region),
		"postal_code":  derefStringPtr(shippingAddr.PostalCode),
		"country_code": shippingAddr.CountryCode,
		"phone":        derefStringPtr(shippingAddr.Phone),
	})

	// Per-variant weight/dims, same lookup createSingleShipment uses —
	// keyed once across every item on the order so each group's parcel
	// build below is a pure slice-and-lookup.
	variantIDs := make([]string, 0, len(items))
	for _, it := range items {
		if it.VariantID != nil {
			variantIDs = append(variantIDs, it.VariantID.String())
		}
	}
	type variantShipRow struct {
		ID          string
		WeightGrams *int
		LengthCM    *decimal.Decimal
		WidthCM     *decimal.Decimal
		HeightCM    *decimal.Decimal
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
	itemsByID := make(map[string]order.OrderItem, len(items))
	for _, it := range items {
		itemsByID[it.ID.String()] = it
	}

	// stockLinesFromItems (checkout_stock.go) deliberately skips order
	// items with a nil/empty variant_id when it computes allocations — a
	// custom or otherwise unstocked line is a supported order shape, and
	// refusing it there "would break every unstocked sale". That was
	// harmless when the parcel was built from ALL of the order's items
	// regardless of allocation. Now the parcel is built per warehouse
	// group from allocations alone, so a variantless item never lands in
	// any group's ItemIDs and would silently vanish from every shipment.
	// Route it into the first group's parcel instead — the
	// highest-priority warehouse (unshippedAllocationGroups orders
	// deterministically by warehouse_id), which is also where a
	// single-warehouse store ships everything from anyway. That routing
	// is only ever applied once per order — see isFirstShipmentOverall
	// below, computed from the order's existing shipments rows rather
	// than the group's position in this call's (remaining-only) groups
	// slice, so a retry after a partial failure can't ship it twice.
	allocatedItemIDs := make(map[string]bool, len(items))
	for _, g := range groups {
		for _, itemID := range g.ItemIDs {
			allocatedItemIDs[itemID] = true
		}
	}
	unallocatedItemIDs := make([]string, 0, len(items))
	for _, it := range items {
		id := it.ID.String()
		if !allocatedItemIDs[id] {
			unallocatedItemIDs = append(unallocatedItemIDs, id)
		}
	}

	// Whether the unallocated items should ride along is decided ONCE,
	// before the loop, off durable state — not off gi==0 inside the loop.
	// gi is only an index into `groups`, and groups comes from
	// unshippedAllocationGroups, which is recomputed REMAINING-only on
	// every call: it folds in only allocations still missing a
	// shipment_id. So gi==0 means "first group THIS call", not "first
	// group ever" — after a partial failure (group A ships, group B's
	// carrier call fails and the handler returns), a retry recomputes
	// groups as [B] alone, B is now gi==0, and the variantless items
	// would be appended to B's parcel too, shipping them a second time
	// with no allocation row to have caught it. Counting this order's
	// existing shipments rows instead is stable across retries: it is
	// zero only on the order's actual first shipment overall, and stays
	// nonzero afterwards regardless of which warehouse group failed or
	// how many times the endpoint is retried.
	var existingShipmentCount int64
	if err := h.db.WithContext(ctx).
		Table("shipments").
		Where("order_id = ?", orderID).
		Count(&existingShipmentCount).Error; err != nil {
		RespondErr(c, fmt.Errorf("shipments: count existing shipments: %w", err), h.logger)
		return
	}
	isFirstShipmentOverall := existingShipmentCount == 0

	const defaultWeightGramsPerUnit = 500
	storeUUID, _ := uuid.Parse(storeID)
	tenantUUID, _ := uuid.Parse(tenantID)

	created := make([]*shipping.ShipmentRecord, 0, len(groups))
	pickupWarnings := make([]string, 0, len(groups))
	for gi, g := range groups {
		wh, err := h.warehouseRepo.ByID(ctx, h.db, g.WarehouseID)
		if err != nil {
			if h.logger != nil {
				h.logger.Error("shipments: allocation group's warehouse_id has no matching row",
					"order_id", orderID.String(), "warehouse_id", g.WarehouseID, "err", err)
			}
			c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
				"error":   "warehouse_not_found",
				"message": fmt.Sprintf("warehouse %s referenced by this order's allocation no longer exists", g.WarehouseID),
				"created": len(created),
			})
			return
		}
		whID, err := uuid.Parse(wh.ID)
		if err != nil {
			// wh.ID comes straight out of the warehouses table's uuid
			// primary key, so a parse failure here means data corruption,
			// not a bad request — 500, not a panic via MustParse.
			if h.logger != nil {
				h.logger.Error("shipments: warehouse row has a malformed id",
					"order_id", orderID.String(), "warehouse_id", wh.ID, "err", err)
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error":   "malformed_warehouse_id",
				"message": err.Error(),
				"created": len(created),
			})
			return
		}
		pickup := pickupAddress{
			Name:          shipping.ManagedWarehouseName(provider, wh.ID, wh.Name),
			Line1:         wh.Line1,
			Line2:         wh.Line2,
			City:          wh.City,
			Region:        wh.Region,
			PostalCode:    wh.PostalCode,
			CountryCode:   wh.CountryCode,
			Phone:         wh.Phone,
			ContactPerson: wh.ContactPerson,
			Email:         wh.Email,
		}

		// Same validation createSingleShipment applies to the carrier
		// config's warehouse — a half-filled warehouse must fail here
		// with a clear message, not be sent to the carrier and come back
		// as an opaque 502.
		if pickup.Line1 == "" || pickup.City == "" || pickup.CountryCode == "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"error":   "warehouse_address_incomplete",
				"message": fmt.Sprintf("warehouse %q's address is not fully configured", pickup.Name),
				"created": len(created),
			})
			return
		}

		fromAddress := shipping.Address{
			Name:        pickup.Name,
			Line1:       pickup.Line1,
			Line2:       pickup.Line2,
			City:        pickup.City,
			Region:      pickup.Region,
			PostalCode:  pickup.PostalCode,
			CountryCode: pickup.CountryCode,
			Phone:       pickup.Phone,
			Email:       pickupEmailOrBuyerFallback(pickup, o.CustomerEmail),
		}

		// Build parcel items from THIS group's allocations — the order
		// items it names, at the allocated quantities, not the whole
		// order — plus, on the order's first group ever, any order item
		// no allocation covers at all (variantless/unstocked lines; see
		// the unallocatedItemIDs comment above). Those ship at their full
		// order quantity since no allocation split them. Gated on
		// isFirstShipmentOverall (existing shipments rows == 0), NOT on
		// gi == 0 — see the comment above that computation for why a
		// positional index isn't safe across retries.
		groupItemIDs := g.ItemIDs
		if gi == 0 && isFirstShipmentOverall && len(unallocatedItemIDs) > 0 {
			groupItemIDs = append(append([]string{}, g.ItemIDs...), unallocatedItemIDs...)
		}
		parcelItems := make([]shipping.ParcelItem, 0, len(groupItemIDs))
		for _, itemID := range groupItemIDs {
			it, ok := itemsByID[itemID]
			if !ok {
				continue
			}
			qty := g.Quantities[itemID]
			if qty == 0 {
				qty = it.Quantity
			}
			p := shipping.ParcelItem{
				Title:       it.TitleSnapshot,
				SKU:         it.SKUSnapshot,
				Quantity:    qty,
				WeightGrams: defaultWeightGramsPerUnit,
			}
			if it.VariantID != nil {
				if vs, ok := shipByVariant[it.VariantID.String()]; ok {
					if vs.WeightGrams != nil && *vs.WeightGrams > 0 {
						p.WeightGrams = *vs.WeightGrams
					}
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
			p.DeclaredUnitPrice = it.UnitPrice.StringFixed(2)
			parcelItems = append(parcelItems, p)
		}
		if len(parcelItems) == 0 {
			// Every itemID this group named was missing from the order's
			// own items — an allocation/order_items data mismatch. Sending
			// a zero-item parcel to a real carrier is worse than refusing:
			// carriers accept it as a valid, empty, billable shipment.
			if h.logger != nil {
				h.logger.Error("shipments: allocation group named no resolvable order items",
					"order_id", orderID.String(), "warehouse_id", g.WarehouseID)
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error":   "empty_parcel",
				"message": fmt.Sprintf("warehouse %q's allocation names no items on this order", pickup.Name),
				"created": len(created),
			})
			return
		}

		// Call the carrier to create shipment.
		carrierRef := h.carrierOrderRef(ctx, provider, orderID, len(created))
		shipment, err := h.svc.CreateShipment(
			ctx,
			carrierRef,
			o.OrderNumber,
			fromAddress,
			toAddress,
			parcelItems,
			req.Service,
			o.CurrencyCode,
			carrier,
		)
		// Self-heal: same as createSingleShipment — Delhivery rejects a
		// label when its pickup location isn't registered on the
		// carrier's side. Secondary warehouses are exactly the ones most
		// likely to have never been registered, so this is the FIRST
		// thing a real multi-warehouse label attempt is likely to hit.
		// Without this, the original #177 failure reappears inside the
		// feature meant to fix it.
		var whErr *shipping.WarehouseNotRegisteredError
		if errors.As(err, &whErr) {
			if syncer, ok := carrier.(shipping.WarehouseSyncer); ok {
				whEmail := pickupEmailOrBuyerFallback(pickup, o.CustomerEmail)
				carrierWh := shipping.Warehouse{
					Name:          pickup.Name,
					Phone:         pickup.Phone,
					Email:         whEmail,
					Address:       strings.TrimSpace(pickup.Line1 + " " + pickup.Line2),
					City:          pickup.City,
					PinCode:       pickup.PostalCode,
					CountryCode:   pickup.CountryCode,
					Region:        pickup.Region,
					ContactPerson: pickup.ContactPerson,
				}
				if regErr := syncer.UpsertWarehouse(ctx, carrierWh); regErr != nil {
					if h.logger != nil {
						h.logger.Error("shipments: warehouse auto-register failed for group",
							"order_id", orderID.String(), "provider", provider,
							"warehouse", pickup.Name, "err", regErr.Error())
					}
					c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
						"error":   "warehouse_register_failed",
						"message": "Couldn't register your pickup location with " + provider + ": " + regErr.Error(),
						"created": len(created),
					})
					return
				}
				if h.logger != nil {
					h.logger.Info("shipments: warehouse auto-registered, retrying label for group",
						"order_id", orderID.String(), "provider", provider,
						"warehouse", pickup.Name)
				}
				shipment, err = h.svc.CreateShipment(
					ctx, carrierRef, o.OrderNumber, fromAddress, toAddress,
					parcelItems, req.Service, o.CurrencyCode, carrier,
				)
			}
		}
		if err != nil {
			// The label already created for an earlier group cannot be
			// un-created at the carrier, so it stays. The failed group
			// keeps shipment_id NULL and a retry will pick up exactly
			// the groups still owing a parcel.
			if h.logger != nil {
				h.logger.Error("shipments: carrier create failed for group",
					"order_id", orderID.String(), "warehouse_id", g.WarehouseID,
					"created", len(created), "error_class", safeCarrierFailure(err), "cause", carrierFailureCause(provider, err))
			}
			c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
				"error":   "carrier_create_failed",
				"message": safeCarrierFailure(err),
				"created": len(created),
			})
			return
		}

		fromJSON, _ := json.Marshal(map[string]any{
			"name":         pickup.Name,
			"line1":        pickup.Line1,
			"line2":        pickup.Line2,
			"city":         pickup.City,
			"region":       pickup.Region,
			"postal_code":  pickup.PostalCode,
			"country_code": pickup.CountryCode,
			"phone":        pickup.Phone,
		})

		rec := &shipping.ShipmentRecord{
			TenantID:          tenantUUID,
			StoreID:           storeUUID,
			OrderID:           orderID,
			Carrier:           provider,
			TrackingNumber:    shipment.TrackingNumber,
			LabelURL:          shipment.LabelURL,
			Status:            "pending",
			ShipFrom:          datatypes.JSON(fromJSON),
			ShipTo:            datatypes.JSON(toJSON),
			CurrencyCode:      o.CurrencyCode,
			EstimatedDelivery: shipment.EstimatedDelivery,
			WarehouseID:       &whID,
			// Response-only fields — not persisted, but carried so the
			// wire DTO can surface them.
			Provider:           provider,
			ProviderShipmentID: shipment.ProviderShipmentID,
			Service:            shipment.Service,
		}

		if err := h.repo.CreateShipment(ctx, rec); err != nil {
			if h.logger != nil {
				h.logger.Error("shipments: persist record for group failed",
					"order_id", orderID.String(), "warehouse_id", g.WarehouseID, "err", err)
			}
			c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
				"error":   "persist_failed",
				"message": err.Error(),
				"created": len(created),
			})
			return
		}
		// From here on the shipment row (and its real carrier label) is
		// persisted, so it counts toward "created" for every remaining
		// error path in this iteration — a stamp failure below does not
		// undo the label that already exists.
		created = append(created, rec)

		// Some carriers (Delhivery) gate the label PDF behind an
		// Authorization header, so the browser can't deep-link directly
		// to the provider's packing-slip URL. Same proxy URL
		// createSingleShipment sets — without it a label exists at the
		// carrier that the admin UI cannot print.
		if rec.LabelURL == "" {
			if _, ok := carrier.(shipping.LabelFetcher); ok {
				rec.LabelURL = fmt.Sprintf("/api/v1/admin/stores/%s/orders/%s/shipments/%s/label",
					storeID, orderID.String(), rec.ID.String())
				if err := h.db.WithContext(ctx).
					Table("shipments").
					Where("id = ?", rec.ID).
					Update("label_url", rec.LabelURL).Error; err != nil && h.logger != nil {
					h.logger.Warn("shipments: persist label_url failed",
						"shipment_id", rec.ID, "err", err)
				}
			}
		}

		// Stamp this group's allocation rows with the shipment that just
		// covered them, so a retry does not re-ship an already-shipped
		// group. This write is what idempotency rests on: if it fails,
		// the group looks unshipped to the next Create() call even
		// though a real, un-cancellable label now exists for it — so a
		// failure here must fail the response, not just log.
		if err := h.db.WithContext(ctx).
			Table("order_allocations").
			Where("order_id = ? AND warehouse_id = ? AND shipment_id IS NULL", orderID, g.WarehouseID).
			Update("shipment_id", rec.ID).Error; err != nil {
			if h.logger != nil {
				h.logger.Error("shipments: stamp allocation shipment_id failed — label exists but allocation not marked shipped",
					"order_id", orderID.String(), "warehouse_id", g.WarehouseID,
					"shipment_id", rec.ID.String(), "err", err)
			}
			c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
				"error":   "allocation_stamp_failed",
				"message": fmt.Sprintf("shipment %s was created but its allocation could not be marked shipped: %s", rec.ID.String(), err.Error()),
				"created": len(created),
			})
			return
		}

		// An order is fulfilled only when every group it owes a parcel for
		// has one. While any allocation still has a NULL shipment_id, the
		// order is partially shipped — a status the schema and the
		// transition table have always allowed but nothing has ever
		// written. Recomputed after EVERY group, not once after the whole
		// loop: a later group in this same call can still fail and abort
		// the request (see the carrier-call and persist-failure aborts
		// above), and the parcel that DID ship a moment ago is real and
		// un-cancellable — the order must reflect that even if the
		// response comes back non-2xx.
		//
		// Best-effort: a failure recomputing or writing fulfilment status
		// must not turn an already-real shipment into a 5xx for the admin —
		// the carrier label already exists and is un-cancellable. But it
		// must not be swallowed either: MarkFulfillmentComplete and
		// MarkPartiallyFulfilled both still have a fulfillment_status
		// precondition of their own (fulfillmentStatusTransitions), so an
		// order already at the target fulfillment_status, or otherwise
		// mid-transition, can leave every parcel shipped while
		// fulfillment_status silently never advances. Surface that on the
		// same pickup-warning channel the response already carries,
		// alongside the log line, so the admin actually sees it.
		var fulfilWarning string
		if h.orderSvc != nil {
			remaining, err := h.unshippedAllocationGroups(ctx, orderID)
			if err != nil {
				if h.logger != nil {
					h.logger.Error("shipments: recount remaining allocation groups failed",
						"order_id", orderID.String(), "err", err)
				}
			} else {
				var fulfilErr error
				var targetStatus string
				if len(remaining) == 0 {
					targetStatus = "fulfilled"
					// MarkFulfillmentComplete, not MarkFulfilled: label
					// creation must move only fulfillment_status.
					// orders.status is terminal at "fulfilled" (status.go),
					// so advancing it here at label-creation time — before
					// pickup — would permanently block Cancel. The manual
					// /fulfill admin endpoint is the deliberate two-axis
					// action; this is not it.
					fulfilErr = h.orderSvc.MarkFulfillmentComplete(ctx, nil, orderID)
				} else {
					targetStatus = "partially fulfilled"
					fulfilErr = h.orderSvc.MarkPartiallyFulfilled(ctx, nil, orderID)
				}
				if fulfilErr != nil {
					if h.logger != nil {
						h.logger.Error("shipments: report order fulfilment status failed",
							"order_id", orderID.String(), "remaining_groups", len(remaining), "err", fulfilErr)
					}
					fulfilWarning = fmt.Sprintf("parcel shipped, but the order could not be marked %s: %s", targetStatus, fulfilErr.Error())
				}
			}
		}

		// Auto-schedule a pickup for THIS group's warehouse — mirrors
		// createSingleShipment, but keyed on the group's own pickup name
		// rather than the carrier config's, since each group can ship
		// from a different warehouse.
		var pickupWarning string
		if carrierCfg.AutoSchedulePickup {
			if ps, ok := carrier.(shipping.PickupScheduler); ok {
				pickupWarning = h.tryAutoSchedulePickup(ctx, rec, ps, carrierCfg, pickup.Name)
			}
		}
		if fulfilWarning != "" {
			if pickupWarning != "" {
				pickupWarning = pickupWarning + "; " + fulfilWarning
			} else {
				pickupWarning = fulfilWarning
			}
		}
		pickupWarnings = append(pickupWarnings, pickupWarning)

		h.appendShipmentEvent(ctx, orderID, rec, order.EventKindShipmentCreated,
			"Shipping label created — package will be picked up shortly.")
		// Deliberately NOT dispatchShipmentDispatchedEmail here: that
		// email means "your order has shipped" and the single-shipment
		// path only ever fires it on the in_transit transition (manual
		// status update or the tracking-sync loop), not at label
		// creation. Firing it here would email the customer at label
		// creation — days before pickup — for every group, then nothing
		// when the parcels actually ship. The existing in_transit
		// trigger already dedups per shipment id and needs no change.
	}

	// The admin client (apps/admin/lib/api/shipping-api.ts) types this
	// endpoint's response as a single ShipmentResponse, matching
	// createSingleShipment's shape — not an array. Returning the first
	// created shipment here keeps that contract intact without touching
	// the frontend; a later PR can teach the client (and this response)
	// about multiple shipments per order.
	resp := toShipmentResponse(created[0])
	// Join every group's warning, not just the first shipment's: a
	// fulfilment-status warning (see above) can land on ANY group in this
	// batch, not necessarily the one whose shipment this response
	// describes, and dropping it here would silently hide the one signal
	// the admin gets that an order is stuck unable to report its true
	// fulfilment state.
	var warnings []string
	for _, w := range pickupWarnings {
		if w != "" {
			warnings = append(warnings, w)
		}
	}
	resp.PickupWarning = strings.Join(warnings, "; ")
	c.JSON(http.StatusCreated, resp)
}

// tryAutoSchedulePickup calls SchedulePickup with the next-business-day
// default and persists the pr_id on the shipment row. It never fails the
// caller's Create response just because the pickup endpoint had a hiccup —
// instead it returns a merchant-facing warning string (empty on success)
// AND writes an admin-only pickup_failed timeline event, so a silently-
// skipped pickup is visible instead of looking like a done shipment.
// Duplicates (same warehouse + date already booked) are treated as success
// so the merchant isn't punished for retrying a shipment on the same day.
func (h *ShipmentsHandler) tryAutoSchedulePickup(
	ctx context.Context,
	rec *shipping.ShipmentRecord,
	ps shipping.PickupScheduler,
	cfg *shipping.CarrierConfig,
	warehouseName string,
) string {
	slot := strings.TrimSpace(cfg.DefaultPickupSlotStart)
	if slot == "" {
		slot = "14:00:00"
	}
	date := nextBusinessDay(time.Now().UTC())
	req := shipping.PickupRequest{
		WarehouseName:        warehouseName,
		Date:                 date,
		TimeStart:            slot,
		ExpectedPackageCount: 1,
	}
	p, err := ps.SchedulePickup(ctx, req)
	if err != nil && !errors.Is(err, shipping.ErrPickupAlreadyScheduled) {
		if h.logger != nil {
			h.logger.Warn("shipments: auto-schedule pickup failed",
				"shipment_id", rec.ID.String(),
				"carrier", rec.Carrier,
				"warehouse", warehouseName,
				"date", date.Format("2006-01-02"),
				"err", err)
		}
		// The label is valid — only the pickup dispatch failed. Record an
		// admin-only timeline event and hand a warning back to the create
		// response so the merchant knows to schedule a pickup manually.
		warning := fmt.Sprintf(
			"Pickup wasn't scheduled automatically: %s. The shipping label is valid — schedule a pickup for this shipment once resolved.",
			err.Error())
		h.appendShipmentEvent(ctx, rec.OrderID, rec,
			order.EventKindPickupFailed, warning)
		return warning
	}
	// Success or duplicate — persist the pickup metadata and append a
	// timeline event either way. The duplicate path still has a valid
	// ScheduledFor on the Pickup so the admin UI "Pickup: <time>" row
	// renders even though the carrier didn't echo back a fresh id.
	if p == nil {
		return ""
	}
	updates := map[string]any{
		"pickup_request_id":    p.ProviderPickupID,
		"pickup_scheduled_for": p.ScheduledFor,
		"updated_at":           time.Now().UTC(),
	}
	if err := h.db.WithContext(ctx).
		Table("shipments").
		Where("id = ?", rec.ID).
		Updates(updates).Error; err != nil {
		if h.logger != nil {
			h.logger.Warn("shipments: persist pickup metadata failed",
				"shipment_id", rec.ID.String(), "err", err)
		}
		// Carrier accepted the pickup; only our metadata write failed.
		// Not a merchant-facing problem — no warning.
		return ""
	}
	rec.PickupRequestID = p.ProviderPickupID
	rec.PickupScheduledFor = &p.ScheduledFor

	desc := fmt.Sprintf("Pickup scheduled for %s.", p.ScheduledFor.Format("Mon, Jan 2 at 15:04"))
	if errors.Is(err, shipping.ErrPickupAlreadyScheduled) {
		desc = fmt.Sprintf("Pickup already on schedule for %s.", p.ScheduledFor.Format("Mon, Jan 2"))
	}
	h.appendShipmentEvent(ctx, rec.OrderID, rec, order.EventKindPickupScheduled, desc)

	if h.logger != nil {
		h.logger.Info("shipments: pickup scheduled",
			"shipment_id", rec.ID.String(),
			"pickup_request_id", p.ProviderPickupID,
			"scheduled_for", p.ScheduledFor,
			"duplicate", errors.Is(err, shipping.ErrPickupAlreadyScheduled))
	}
	return ""
}

// nextBusinessDay returns the next Mon–Sat date after t. Delhivery
// treats Sundays as non-operational — submitting a Sunday pickup_date
// is accepted silently but no agent is dispatched — so we skip to
// Monday. We deliberately do NOT handle Indian public holidays here:
// the calendar is long, merchant-specific, and Delhivery's own UI
// handles the rollover on their side. Merchants who need a precise
// date can still use the manual reschedule endpoint.
func nextBusinessDay(t time.Time) time.Time {
	d := t.AddDate(0, 0, 1)
	for d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// ─────────────────────────────────────────────────────────────────────────
// Manual pickup reschedule — POST .../shipments/:shipmentId/pickup/schedule
// ─────────────────────────────────────────────────────────────────────────

// SchedulePickupRequest is the wire body for manual pickup scheduling.
// Both fields are optional; blank values fall back to the carrier
// config's default_pickup_slot_start and the next business day from
// now. Date format matches Delhivery's — "YYYY-MM-DD".
type SchedulePickupRequest struct {
	Date      string `json:"date"`
	SlotStart string `json:"slot_start"`
}

// SchedulePickup handles POST
// /admin/stores/:storeId/orders/:id/shipments/:shipmentId/pickup/schedule.
// Merchants hit this from the "Reschedule pickup" button in the admin
// order panel when the auto-schedule on create missed (wallet low,
// carrier outage) or they want to move the pickup to a different day.
// Returns the updated shipment DTO so the client can echo the new row
// without a separate refetch.
func (h *ShipmentsHandler) SchedulePickup(c *gin.Context) {
	if automatedDeliveryDisabled(c, h.manualDelivery) {
		return
	}
	ctx := c.Request.Context()
	storeID := c.Param("storeId")
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("id", "must be a uuid"), h.logger)
		return
	}
	shipmentID, err := uuid.Parse(c.Param("shipmentId"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("shipmentId", "must be a uuid"), h.logger)
		return
	}

	var req SchedulePickupRequest
	// Body is optional on this endpoint — the empty-body "use the
	// defaults" case is the most common manual action. Tolerate the
	// missing-body / invalid-json case by treating it as zero.
	_ = c.ShouldBindJSON(&req)

	rec, err := h.repo.GetShipmentByID(ctx, shipmentID)
	if err != nil || rec.OrderID != orderID || rec.StoreID.String() != storeID {
		RespondErr(c, apperrors.NotFound("shipment"), h.logger)
		return
	}

	carrierCfg, err := h.repo.GetCarrierConfig(ctx, storeID, rec.Carrier)
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("provider",
			fmt.Sprintf("no active carrier config for %q", rec.Carrier)), h.logger)
		return
	}
	apiKey, secretKey, err := h.resolveCarrierCreds(ctx, carrierCfg)
	if err != nil {
		RespondErr(c, fmt.Errorf("shipments: %w", err), h.logger)
		return
	}
	h.maybeRewrapCarrierCreds(ctx, carrierCfg, apiKey, secretKey)
	carrier, err := shipping.NewCarrier(rec.Carrier, apiKey, secretKey, carrierCfg.Mode)
	if err != nil {
		RespondErr(c, fmt.Errorf("shipments: create carrier: %w", err), h.logger)
		return
	}

	ps, ok := carrier.(shipping.PickupScheduler)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{
			"error":   "unsupported_by_carrier",
			"message": fmt.Sprintf("carrier %q does not support pickup scheduling", rec.Carrier),
		})
		return
	}

	// Resolve date: explicit request > next business day from now.
	date := nextBusinessDay(time.Now().UTC())
	if strings.TrimSpace(req.Date) != "" {
		parsed, perr := time.Parse("2006-01-02", strings.TrimSpace(req.Date))
		if perr != nil {
			RespondErr(c, apperrors.ValidationFailed("date", "must be YYYY-MM-DD"), h.logger)
			return
		}
		date = parsed
	}
	// Resolve slot: explicit request > config default > 14:00:00.
	slot := strings.TrimSpace(req.SlotStart)
	if slot == "" {
		slot = strings.TrimSpace(carrierCfg.DefaultPickupSlotStart)
	}
	if slot == "" {
		slot = "14:00:00"
	}

	// #484: WarehouseName used to come straight off carrierCfg's legacy
	// column; it now goes through the same warehouses-row resolution as
	// the rest of this file.
	p, schedErr := ps.SchedulePickup(ctx, shipping.PickupRequest{
		WarehouseName:        h.resolvePickupAddress(ctx, carrierCfg).Name,
		Date:                 date,
		TimeStart:            slot,
		ExpectedPackageCount: 1,
	})
	if schedErr != nil && !errors.Is(schedErr, shipping.ErrPickupAlreadyScheduled) {
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
			"error":   "pickup_schedule_failed",
			"message": schedErr.Error(),
		})
		return
	}

	updates := map[string]any{
		"pickup_request_id":    p.ProviderPickupID,
		"pickup_scheduled_for": p.ScheduledFor,
		"updated_at":           time.Now().UTC(),
	}
	if err := h.db.WithContext(ctx).
		Table("shipments").
		Where("id = ?", shipmentID).
		Updates(updates).Error; err != nil {
		RespondErr(c, fmt.Errorf("shipments: persist pickup: %w", err), h.logger)
		return
	}
	rec.PickupRequestID = p.ProviderPickupID
	rec.PickupScheduledFor = &p.ScheduledFor

	desc := fmt.Sprintf("Pickup rescheduled for %s.", p.ScheduledFor.Format("Mon, Jan 2 at 15:04"))
	if errors.Is(schedErr, shipping.ErrPickupAlreadyScheduled) {
		desc = fmt.Sprintf("Pickup already on schedule for %s.", p.ScheduledFor.Format("Mon, Jan 2"))
	}
	h.appendShipmentEvent(ctx, rec.OrderID, rec, order.EventKindPickupScheduled, desc)

	c.JSON(http.StatusOK, toShipmentResponse(rec))
}

// derefStringPtr returns "" when the input is nil — used while building
// ship_to / ship_from JSONB from the OrderAddress's nullable columns.
func derefStringPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// appendShipmentEvent writes a row into order_events describing a
// shipment lifecycle transition. Separate from the main response path
// so failures don't block the user-visible action.
func (h *ShipmentsHandler) appendShipmentEvent(
	ctx context.Context,
	orderID uuid.UUID,
	rec *shipping.ShipmentRecord,
	kind order.EventKind,
	description string,
) {
	provider := rec.Provider
	if provider == "" {
		provider = rec.Carrier
	}
	if shipping.IsSimulatedProvider(provider) && !strings.HasPrefix(description, "Simulation:") {
		description = "Simulation: " + description
	}

	evt := &order.OrderEvent{
		OrderID: orderID,
		Kind:    string(kind),
		Payload: order.EncodeShipment(order.ShipmentEventPayload{
			ShipmentID:     rec.ID.String(),
			Carrier:        provider,
			TrackingNumber: rec.TrackingNumber,
			Status:         rec.Status,
			Description:    description,
		}),
	}
	if err := h.db.WithContext(ctx).Create(evt).Error; err != nil && h.logger != nil {
		h.logger.Error("shipments: append event failed",
			"order_id", orderID, "kind", kind, "err", err)
	}
}

// ─────────────────────────────────────────────────────────────────────────
// Status advance — PATCH .../shipments/:shipmentId/status
// ─────────────────────────────────────────────────────────────────────────

// UpdateStatusRequest is the wire body for advancing a shipment through
// its tracking lifecycle. Accepted values: in_transit,
// out_for_delivery, delivered, exception.
type UpdateStatusRequest struct {
	Status      string `json:"status" binding:"required"`
	Description string `json:"description,omitempty"`
}

var shipmentStatusKinds = map[string]order.EventKind{
	"in_transit":       order.EventKindShipmentInTransit,
	"out_for_delivery": order.EventKindShipmentOutForDelivery,
	"delivered":        order.EventKindShipmentDelivered,
	"exception":        order.EventKindShipmentException,
}

var shipmentStatusDefaultCopy = map[string]string{
	"in_transit":       "Package is on its way.",
	"out_for_delivery": "Out for delivery — it will arrive today.",
	"delivered":        "Package delivered.",
	"exception":        "Delivery exception — we're looking into it.",
}

// UpdateStatus handles PATCH /admin/stores/:storeId/orders/:id/shipments/:shipmentId/status.
func (h *ShipmentsHandler) UpdateStatus(c *gin.Context) {
	ctx := c.Request.Context()

	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("id", "must be a uuid"), h.logger)
		return
	}
	shipmentID, err := uuid.Parse(c.Param("shipmentId"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("shipmentId", "must be a uuid"), h.logger)
		return
	}

	var req UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", err.Error()), h.logger)
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	kind, ok := shipmentStatusKinds[status]
	if !ok {
		RespondErr(c, apperrors.ValidationFailed("status",
			"must be one of in_transit, out_for_delivery, delivered, exception"), h.logger)
		return
	}

	// Resolve by the shipment's own id — not the order's — so any parcel
	// on a multi-warehouse order can be advanced, not just the one
	// GetShipmentByOrderID happens to pick. The order/store checks below
	// are a real authorisation boundary (a shipment id from another order
	// or store must still 404), so they stay.
	rec, err := h.repo.GetShipmentByID(ctx, shipmentID)
	if err != nil {
		RespondErr(c, apperrors.NotFound("shipment"), h.logger)
		return
	}
	if rec.OrderID != orderID || rec.StoreID.String() != c.Param("storeId") {
		RespondErr(c, apperrors.NotFound("shipment"), h.logger)
		return
	}

	// Update the shipment row + stamp the relevant timestamp. The
	// shipped_at/delivered_at columns exist in the schema but aren't on
	// the GORM model; write them with a raw field update.
	now := time.Now().UTC()
	fields := map[string]any{"status": status, "updated_at": now}
	if status == "in_transit" {
		fields["shipped_at"] = now
	}
	if status == "delivered" {
		fields["delivered_at"] = now
	}
	if err := h.db.WithContext(ctx).
		Table("shipments").
		Where("id = ?", shipmentID).
		Updates(fields).Error; err != nil {
		RespondErr(c, fmt.Errorf("shipments: update status: %w", err), h.logger)
		return
	}

	rec.Status = status

	desc := req.Description
	if desc == "" {
		desc = shipmentStatusDefaultCopy[status]
	}
	h.appendShipmentEvent(ctx, orderID, rec, kind, desc)

	// Customer notification: shipment just moved into "in_transit" —
	// fire the "your order has shipped" email so the buyer gets
	// tracking visibility. Detached background context.
	if status == "in_transit" {
		h.dispatchShipmentDispatchedEmail(orderID, rec)
	}

	// Customer notification: shipment just moved into "delivered" — fire
	// the receipt email. Detached from the request context so the merchant
	// gets a fast 200 even if SendGrid is slow.
	if status == "delivered" {
		h.dispatchReceiptEmail(orderID)
		fulfilledMsg := "An order was marked delivered."
		fulfilledResource := "order"
		notification.Emit(ctx, h.notify, h.logger, notification.Notification{
			TenantID:     rec.TenantID,
			StoreID:      rec.StoreID,
			Type:         notification.TypeOrderFulfilled,
			Title:        "Order fulfilled",
			Message:      &fulfilledMsg,
			ResourceType: &fulfilledResource,
			ResourceID:   &orderID,
		})
	}

	c.JSON(http.StatusOK, toShipmentResponse(rec))
}

// GetByOrder handles GET /admin/stores/:storeId/orders/:id/shipments.
//
// Without ?all=true it keeps the pre-#496 response shape (a single object,
// or null) so the existing admin client keeps working — but now
// deterministically the FIRST parcel (created_at ASC, id ASC), not an
// arbitrary one. With ?all=true it returns every parcel on the order as a
// JSON array, letting a multi-warehouse order's second (and later) parcel
// be seen at all.
func (h *ShipmentsHandler) GetByOrder(c *gin.Context) {
	ctx := c.Request.Context()

	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("id", "must be a uuid"), h.logger)
		return
	}
	storeID := c.Param("storeId")

	if c.Query("all") == "true" {
		recs, err := h.repo.ListShipmentsByOrderID(ctx, orderID)
		if err != nil {
			RespondErr(c, fmt.Errorf("shipments: list by order: %w", err), h.logger)
			return
		}
		out := make([]ShipmentResponse, 0, len(recs))
		for i := range recs {
			rec := &recs[i]
			if rec.StoreID.String() != storeID {
				continue
			}
			out = append(out, toShipmentResponse(rec))
		}
		c.JSON(http.StatusOK, out)
		return
	}

	rec, err := h.repo.GetShipmentByOrderID(ctx, orderID)
	if err != nil {
		// No shipment found — return null.
		c.JSON(http.StatusOK, nil)
		return
	}

	// Verify the shipment belongs to this store.
	if rec.StoreID.String() != storeID {
		c.JSON(http.StatusOK, nil)
		return
	}

	c.JSON(http.StatusOK, toShipmentResponse(rec))
}

// Delete handles DELETE /admin/stores/:storeId/orders/:id/shipments/:shipmentId.
//
// Used to clear a shipment record so the merchant can retry "Create
// shipping label" against the real carrier. Specifically needed for
// any rows carrying TEST-DLV-* tracking numbers from the old test-mode
// stub — they can never produce a real label and would otherwise
// block the admin from retrying. Also handy when a carrier API call
// succeeded but the operator wants to cancel before pickup.
//
// We do NOT call the carrier's cancel endpoint here — that is a
// separate operator action (Delhivery charges for cancelled pickups
// that have already been scheduled). This endpoint only drops the
// local record.
func (h *ShipmentsHandler) Delete(c *gin.Context) {
	ctx := c.Request.Context()
	storeID := c.Param("storeId")
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("id", "must be a uuid"), h.logger)
		return
	}
	shipmentID, err := uuid.Parse(c.Param("shipmentId"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("shipmentId", "must be a uuid"), h.logger)
		return
	}

	rec, err := h.repo.GetShipmentByID(ctx, shipmentID)
	if err != nil || rec.OrderID != orderID || rec.StoreID.String() != storeID {
		RespondErr(c, apperrors.NotFound("shipment"), h.logger)
		return
	}

	if err := h.db.WithContext(ctx).
		Table("shipments").
		Where("id = ?", shipmentID).
		Delete(nil).Error; err != nil {
		RespondErr(c, fmt.Errorf("shipments: delete: %w", err), h.logger)
		return
	}

	h.appendShipmentEvent(ctx, orderID, rec, order.EventKindShipmentCreated,
		"Shipment record cleared — ready to regenerate shipping label.")

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ─────────────────────────────────────────────────────────────────────────
// Label PDF — download + email
// ─────────────────────────────────────────────────────────────────────────

// LabelMailer sends the shipping-label PDF as an email attachment.
// Kept as an interface so this package doesn't depend on a specific
// transport — main.go wires shipping.EmailLabelMailer on top of the
// shared internal/email sender (SendGrid → Resend in prod, log-only
// when no provider keys are configured).
type LabelMailer interface {
	SendLabel(ctx context.Context, in shipping.LabelEmailPayload) error
}

// fetchLabelBytes loads the shipment + carrier config, decrypts the
// credentials, and calls FetchLabel on the carrier. Shared by
// DownloadLabel and EmailLabel so the two surfaces stay in lock-step.
func (h *ShipmentsHandler) fetchLabelBytes(ctx context.Context, storeID string, orderID, shipmentID uuid.UUID) (*shipping.ShipmentRecord, []byte, string, error) {
	rec, err := h.repo.GetShipmentByID(ctx, shipmentID)
	if err != nil {
		return nil, nil, "", apperrors.NotFound("shipment")
	}
	if rec.OrderID != orderID || rec.StoreID.String() != storeID {
		return nil, nil, "", apperrors.NotFound("shipment")
	}
	if rec.TrackingNumber == "" {
		return nil, nil, "", apperrors.ValidationFailed("shipment", "tracking number not yet assigned by carrier")
	}
	// Guard against stubbed waybills from the pre-fix era. The old
	// test-mode fallback wrote "TEST-DLV-<nanos>" into tracking_number
	// so the admin journey could proceed without a registered
	// warehouse. Those rows still live in the DB and will happily hit
	// Delhivery's packing_slip endpoint with a waybill the carrier
	// never heard of — producing a JSON error the browser saves as
	// "label.txt". Refuse to call out to the carrier for stubs and
	// tell the merchant to delete + recreate the shipment.
	if strings.HasPrefix(rec.TrackingNumber, "TEST-DLV-") {
		return nil, nil, "", apperrors.ValidationFailed("shipment",
			"this shipment has a mock tracking number from an earlier test run and will never produce a real label — delete it and click 'Create shipping label' again")
	}

	// If the carrier returned a public download URL on create
	// (ShipStation /v2/downloads/..., Sendle's S3 link, etc.), just GET
	// that URL and stream the bytes back. Saves a round-trip through
	// the carrier API, and unblocks carriers that don't implement
	// LabelFetcher (anything other than Delhivery today). Skip our own
	// proxy URL — that recurses.
	if strings.HasPrefix(rec.LabelURL, "https://") || strings.HasPrefix(rec.LabelURL, "http://") {
		pdf, ct, err := fetchLabelByURL(ctx, rec.LabelURL)
		if err != nil {
			return nil, nil, "", fmt.Errorf("shipments: fetch label url: %w", err)
		}
		return rec, pdf, ct, nil
	}

	carrierCfg, err := h.repo.GetCarrierConfig(ctx, storeID, rec.Carrier)
	if err != nil {
		return nil, nil, "", apperrors.ValidationFailed("provider",
			fmt.Sprintf("no active carrier config for %q", rec.Carrier))
	}
	apiKey, secretKey, err := h.resolveCarrierCreds(ctx, carrierCfg)
	if err != nil {
		return nil, nil, "", fmt.Errorf("shipments: %w", err)
	}
	h.maybeRewrapCarrierCreds(ctx, carrierCfg, apiKey, secretKey)
	carrier, err := shipping.NewCarrier(rec.Carrier, apiKey, secretKey, carrierCfg.Mode)
	if err != nil {
		return nil, nil, "", fmt.Errorf("shipments: create carrier: %w", err)
	}
	fetcher, ok := carrier.(shipping.LabelFetcher)
	if !ok {
		return nil, nil, "", apperrors.ValidationFailed("provider",
			fmt.Sprintf("carrier %q does not expose a label endpoint", rec.Carrier))
	}
	pdf, ct, err := fetcher.FetchLabel(ctx, rec.TrackingNumber)
	if err != nil {
		return nil, nil, "", fmt.Errorf("shipments: fetch label: %w", err)
	}
	return rec, pdf, ct, nil
}

// fetchLabelByURL streams a public label URL back as bytes. Used for
// carriers (ShipEngine, Sendle) that return a downloadable URL on
// CreateShipment instead of requiring a separate authenticated call.
func fetchLabelByURL(ctx context.Context, url string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("upstream label fetch returned %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/pdf"
	}
	return body, ct, nil
}

// DownloadLabel handles GET /admin/stores/:storeId/orders/:id/shipments/:shipmentId/label.
// Streams the PDF as an attachment; browser triggers a file download.
func (h *ShipmentsHandler) DownloadLabel(c *gin.Context) {
	if automatedDeliveryDisabled(c, h.manualDelivery) {
		return
	}
	ctx := c.Request.Context()
	storeID := c.Param("storeId")
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("id", "must be a uuid"), h.logger)
		return
	}
	shipmentID, err := uuid.Parse(c.Param("shipmentId"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("shipmentId", "must be a uuid"), h.logger)
		return
	}
	rec, pdf, ct, err := h.fetchLabelBytes(ctx, storeID, orderID, shipmentID)
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	filename := fmt.Sprintf("shipping-label-%s.pdf", rec.TrackingNumber)
	c.Header("Content-Type", ct)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("Content-Length", fmt.Sprintf("%d", len(pdf)))
	c.Data(http.StatusOK, ct, pdf)
}

// EmailLabelRequest is the wire body for POST .../shipments/:shipmentId/label/email.
type EmailLabelRequest struct {
	Recipient string `json:"recipient" binding:"required,email"`
}

// EmailLabel handles POST /admin/stores/:storeId/orders/:id/shipments/:shipmentId/label/email.
// Fetches the label PDF from the carrier and emails it as an attachment
// to the nominated address. Useful when the fulfilment staff is not
// the same person who physically prints labels (e.g. a 3PL warehouse).
func (h *ShipmentsHandler) EmailLabel(c *gin.Context) {
	if automatedDeliveryDisabled(c, h.manualDelivery) {
		return
	}
	if h.labelMailer == nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
			"error":   "mailer_unavailable",
			"message": "Label email is not configured for this deployment.",
		})
		return
	}

	ctx := c.Request.Context()
	storeID := c.Param("storeId")
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("id", "must be a uuid"), h.logger)
		return
	}
	shipmentID, err := uuid.Parse(c.Param("shipmentId"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("shipmentId", "must be a uuid"), h.logger)
		return
	}

	var req EmailLabelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", err.Error()), h.logger)
		return
	}

	rec, pdf, ct, err := h.fetchLabelBytes(ctx, storeID, orderID, shipmentID)
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}

	// Resolve the order number, then the store's public sender identity
	// through the shared loader (#718) rather than a fourth hand-written
	// copy of the stores/store_branding join — that duplication was how
	// three of these call sites ended up missing the contact address.
	var meta struct {
		OrderNumber string `gorm:"column:order_number"`
		StoreID     string `gorm:"column:store_id"`
	}
	_ = h.db.WithContext(ctx).Raw(`
		SELECT o.order_number, o.store_id
		FROM orders o WHERE o.id = ? LIMIT 1`, orderID).Scan(&meta).Error

	var store storeidentity.Store
	if sid, err := uuid.Parse(meta.StoreID); err == nil {
		// Best-effort, like the lookup it replaced: a failure here costs
		// the store branding on the envelope, not the label email.
		if loaded, lerr := storeidentity.NewDBLoader(h.db).Load(ctx, sid); lerr == nil {
			store = loaded
		} else if h.logger != nil {
			h.logger.Warn("shipments: store identity lookup failed",
				"order_id", orderID, "err", lerr)
		}
	}

	if err := h.labelMailer.SendLabel(ctx, shipping.LabelEmailPayload{
		Recipient:         strings.TrimSpace(req.Recipient),
		TenantID:          store.TenantID,
		StoreName:         store.Name,
		StoreSlug:         store.Slug,
		StoreContactEmail: store.ReplyTo(),
		OrderNumber:       meta.OrderNumber,
		Carrier:           rec.Carrier,
		TrackingNumber:    rec.TrackingNumber,
		PDF:               pdf,
		ContentType:       ct,
		Filename:          fmt.Sprintf("shipping-label-%s.pdf", rec.TrackingNumber),
	}); err != nil {
		if h.logger != nil {
			h.logger.Error("shipments: label email dispatch failed",
				"shipment_id", shipmentID, "err", err)
		}
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
			"error":   "email_dispatch_failed",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"ok":        true,
		"recipient": req.Recipient,
	})
}

// ─────────────────────────────────────────────────────────────────────────
// Tracking sync — pull latest status from the carrier
// ─────────────────────────────────────────────────────────────────────────

// RefreshTracking handles POST /admin/stores/:storeId/orders/:id/shipments/:shipmentId/tracking/refresh.
// Calls the carrier's tracking API and, if the upstream status has
// advanced, persists the new status + writes an order_events row so the
// customer-facing timeline reflects reality. Returns the (possibly
// updated) shipment record.
func (h *ShipmentsHandler) RefreshTracking(c *gin.Context) {
	if automatedDeliveryDisabled(c, h.manualDelivery) {
		return
	}
	ctx := c.Request.Context()
	storeID := c.Param("storeId")
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("id", "must be a uuid"), h.logger)
		return
	}
	shipmentID, err := uuid.Parse(c.Param("shipmentId"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("shipmentId", "must be a uuid"), h.logger)
		return
	}

	rec, err := h.repo.GetShipmentByID(ctx, shipmentID)
	if err != nil || rec.OrderID != orderID || rec.StoreID.String() != storeID {
		RespondErr(c, apperrors.NotFound("shipment"), h.logger)
		return
	}
	if rec.TrackingNumber == "" {
		RespondErr(c, apperrors.ValidationFailed("shipment", "no tracking number yet"), h.logger)
		return
	}

	carrierCfg, err := h.repo.GetCarrierConfig(ctx, storeID, rec.Carrier)
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("provider",
			fmt.Sprintf("no active carrier config for %q", rec.Carrier)), h.logger)
		return
	}
	apiKey, secretKey, err := h.resolveCarrierCreds(ctx, carrierCfg)
	if err != nil {
		RespondErr(c, fmt.Errorf("shipments: %w", err), h.logger)
		return
	}
	h.maybeRewrapCarrierCreds(ctx, carrierCfg, apiKey, secretKey)
	carrier, err := shipping.NewCarrier(rec.Carrier, apiKey, secretKey, carrierCfg.Mode)
	if err != nil {
		RespondErr(c, fmt.Errorf("shipments: create carrier: %w", err), h.logger)
		return
	}

	tracking, err := carrier.GetTracking(ctx, rec.TrackingNumber)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{
			"error":   "tracking_fetch_failed",
			"message": err.Error(),
		})
		return
	}

	if _, err := h.AdvanceShipmentFromTracking(ctx, rec, tracking); err != nil {
		RespondErr(c, err, h.logger)
		return
	}

	c.JSON(http.StatusOK, toShipmentResponse(rec))
}

// AdvanceShipmentFromTracking applies a carrier tracking response to
// the local shipment row. Returns (changed, err). changed==true means
// the status transitioned and callers should count the row as
// updated.
//
// Shared by RefreshTracking (single-shipment, on-demand),
// SyncAllOpenShipments (background poller, every 2 min), and the
// public Delhivery webhook receiver (push path). Centralizing the
// mutation here keeps all three entry points in lock-step — if one
// ever advances a shipment the others can't, the timeline drifts and
// the customer sees conflicting state. Exported so the public
// webhook handler can call into the same code without importing the
// admin package directly (avoids an import cycle).
//
// Caller owns the carrier timeout (this helper is context-respecting).
// rec is mutated in place: its Status is updated when the transition
// persists, so the caller can echo it back.
func (h *ShipmentsHandler) AdvanceShipmentFromTracking(
	ctx context.Context,
	rec *shipping.ShipmentRecord,
	tracking *shipping.Tracking,
) (bool, error) {
	if tracking == nil {
		return false, nil
	}
	// Map the carrier's coarse status onto our internal status vocab.
	// GetTracking returns one of "in_transit", "delivered", "exception".
	// We leave "out_for_delivery" / fine-grained states to the per-scan
	// heuristics inside the carrier (Delhivery surfaces "OFD" scans
	// through tracking.Events rather than the top-level status).
	newStatus := tracking.Status
	if newStatus == "" || newStatus == rec.Status {
		return false, nil
	}
	// Don't regress — delivered is terminal.
	statusOrder := []string{"pending", "created", "ready_for_pickup", "in_transit", "out_for_delivery", "delivered"}
	cur := indexOf(statusOrder, rec.Status)
	next := indexOf(statusOrder, newStatus)
	if cur >= 0 && next >= 0 && next < cur {
		return false, nil
	}

	now := time.Now().UTC()
	fields := map[string]any{"status": newStatus, "updated_at": now}
	if newStatus == "in_transit" && rec.Status != "in_transit" {
		fields["shipped_at"] = now
	}
	if newStatus == "delivered" {
		fields["delivered_at"] = now
	}
	if rec.Carrier == "shippit" {
		changed, err := h.saveShippitTracking(ctx, rec, newStatus, fields)
		if err != nil || !changed {
			return false, err
		}
		rec.Status = newStatus
	} else {
		update := h.db.WithContext(ctx).Table("shipments").Where("id = ?", rec.ID)
		result := update.Updates(fields)
		if result.Error != nil {
			return false, fmt.Errorf("shipments: update status: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return false, nil
		}
		rec.Status = newStatus

		kind, ok := shipmentStatusKinds[newStatus]
		if ok {
			desc := shipmentStatusDefaultCopy[newStatus]
			if len(tracking.Events) > 0 {
				last := tracking.Events[len(tracking.Events)-1]
				if last.Description != "" {
					desc = last.Description
				}
			}
			h.appendShipmentEvent(ctx, rec.OrderID, rec, kind, desc)
		}
	}
	// Customer email on in_transit transition. Dedup'd at the DB layer
	// via shipments.dispatched_email_sent_at — if the admin's manual
	// PATCH /shipments/:id/status path got here first the email already
	// fired, and dispatchShipmentDispatchedEmail will see 0 rows
	// affected on its gate UPDATE and skip silently.
	if newStatus == "in_transit" {
		h.dispatchShipmentDispatchedEmail(rec.OrderID, rec)
	}
	if newStatus == "delivered" {
		h.dispatchReceiptEmail(rec.OrderID)
		// Fire the in-app notification for the merchant — same path
		// the manual UpdateStatus handler uses so the sync loop's
		// transitions are indistinguishable from human actions.
		fulfilledMsg := "An order was marked delivered."
		fulfilledResource := "order"
		orderID := rec.OrderID
		notification.Emit(ctx, h.notify, h.logger, notification.Notification{
			TenantID:     rec.TenantID,
			StoreID:      rec.StoreID,
			Type:         notification.TypeOrderFulfilled,
			Title:        "Order fulfilled",
			Message:      &fulfilledMsg,
			ResourceType: &fulfilledResource,
			ResourceID:   &orderID,
		})
	}

	return true, nil
}

func indexOf(xs []string, x string) int {
	for i, v := range xs {
		if v == x {
			return i
		}
	}
	return -1
}

func (h *ShipmentsHandler) shipmentDetails(ctx context.Context, pickup pickupAddress, o order.Order, shippingAddr order.OrderAddress, items []order.OrderItem) (shipping.Address, shipping.Address, []shipping.ParcelItem) {
	// Build origin address from warehouse config. Email prefers the
	// warehouse's own email (#483 — collected via admin → Settings →
	// Shipping and stored on the warehouses row), falling back to the
	// buyer's order email for pickups still resolved from the legacy
	// warehouse_* columns, which never carried an email at all (see
	// resolvePickupAddress).
	fromAddress := shipping.Address{
		Name:        pickup.Name,
		Line1:       pickup.Line1,
		Line2:       pickup.Line2,
		City:        pickup.City,
		Region:      pickup.Region,
		PostalCode:  pickup.PostalCode,
		CountryCode: pickup.CountryCode,
		Phone:       pickup.Phone,
		Email:       pickupEmailOrBuyerFallback(pickup, o.CustomerEmail),
	}

	// Build destination address from order. Email comes from the order
	// (always present — required at checkout) so the destination contact
	// validation passes.
	toAddress := shipping.Address{
		Name:        shippingAddr.Name,
		Line1:       shippingAddr.Line1,
		City:        shippingAddr.City,
		CountryCode: shippingAddr.CountryCode,
		Email:       o.CustomerEmail,
	}
	if shippingAddr.Line2 != nil {
		toAddress.Line2 = *shippingAddr.Line2
	}
	if shippingAddr.Region != nil {
		toAddress.Region = *shippingAddr.Region
	}
	if shippingAddr.PostalCode != nil {
		toAddress.PostalCode = *shippingAddr.PostalCode
	}
	if shippingAddr.Phone != nil {
		toAddress.Phone = *shippingAddr.Phone
	}

	// Build parcel items from order items. ShipEngine (and every other
	// real carrier) rejects label creation when total weight is 0 —
	// "Weight is required for the package." So look up per-variant
	// weight + dims from product_variants and stamp them on the parcel
	// items. Mirrors the same lookup the storefront checkout does in
	// services/marketplace-api/internal/handlers/storefront/checkout_ext.go
	// (commit 8acdf31). Falls back to a 500g default per unit when the
	// merchant left weight blank, so we still produce a label rather
	// than dead-end the merchant.
	variantIDs := make([]string, 0, len(items))
	for _, it := range items {
		if it.VariantID != nil {
			variantIDs = append(variantIDs, it.VariantID.String())
		}
	}
	type variantShipRow struct {
		ID          string
		WeightGrams *int
		LengthCM    *decimal.Decimal
		WidthCM     *decimal.Decimal
		HeightCM    *decimal.Decimal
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

	const defaultWeightGramsPerUnit = 500
	parcelItems := make([]shipping.ParcelItem, 0, len(items))
	for _, it := range items {
		p := shipping.ParcelItem{
			Title:       it.TitleSnapshot,
			SKU:         it.SKUSnapshot,
			Quantity:    it.Quantity,
			WeightGrams: defaultWeightGramsPerUnit,
		}
		if it.VariantID != nil {
			if vs, ok := shipByVariant[it.VariantID.String()]; ok {
				if vs.WeightGrams != nil && *vs.WeightGrams > 0 {
					p.WeightGrams = *vs.WeightGrams
				}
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
		parcelItems = append(parcelItems, p)
	}

	return fromAddress, toAddress, parcelItems
}

// A webhook and the fallback worker can read the same shipment. Only the
// winning status update writes an event. Both writes must succeed for the
// webhook to be acknowledged, so retries can recover from a failed insert.
func (h *ShipmentsHandler) saveShippitTracking(ctx context.Context, rec *shipping.ShipmentRecord, status string, fields map[string]any) (bool, error) {
	if rec.Status == "delivered" || rec.Status == "cancelled" {
		return false, nil
	}
	kind, description := shipmentStatusKinds[status], shipmentStatusDefaultCopy[status]
	switch status {
	case "ready_for_pickup":
		kind, description = "shipment_ready_for_pickup", "Ready for courier pickup."
	case "cancelled":
		kind, description = "shipment_cancelled", "Shipment cancelled."
	}
	changed := false
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Table("shipments").Where("id=? AND tenant_id=? AND store_id=? AND order_id=? AND carrier='shippit' AND status=?", rec.ID, rec.TenantID, rec.StoreID, rec.OrderID, rec.Status).Updates(fields)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		changed = true
		if kind == "" {
			return nil
		}
		return tx.Create(&order.OrderEvent{OrderID: rec.OrderID, Kind: string(kind),
			Payload: order.EncodeShipment(order.ShipmentEventPayload{
				ShipmentID: rec.ID.String(), Carrier: rec.Carrier, TrackingNumber: rec.TrackingNumber,
				Status: status, Description: description,
			}),
		}).Error
	})
	if err != nil {
		return false, errors.New("shippit: could not persist tracking update")
	}
	return changed, nil
}

// carrierOrderRef is the order reference sent to the carrier. Delhivery
// refuses an order id it has seen before, even for a cancelled waybill, so a
// cancelled or removed shipment, or a second warehouse, could never be
// booked. Each Delhivery attempt after the first gets a suffix numbered from
// the order's shipment events; a retry after a lost reply reuses the same
// number, so Delhivery still blocks a true duplicate. Other carriers keep the
// plain order id, which their order sync relies on.
func (h *ShipmentsHandler) carrierOrderRef(ctx context.Context, provider string, orderID uuid.UUID, offset int) string {
	if shipping.AdapterProvider(provider) != "delhivery" {
		return orderID.String()
	}
	var prior int64
	if h.db != nil {
		_ = h.db.WithContext(ctx).Table("order_events").
			Where("order_id = ? AND kind = ?", orderID, string(order.EventKindShipmentCreated)).
			Count(&prior).Error
	}
	return delhiveryOrderRef(orderID.String(), int(prior)+offset)
}

// delhiveryOrderRef: attempt 0 is the plain order id, then id-2, id-3, ...
func delhiveryOrderRef(orderID string, priorAttempts int) string {
	if priorAttempts <= 0 {
		return orderID
	}
	return fmt.Sprintf("%s-%d", orderID, priorAttempts+1)
}
