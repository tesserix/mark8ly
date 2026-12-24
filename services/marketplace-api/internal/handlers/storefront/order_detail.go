// Package storefront — order_detail.go: GET /storefront/stores/:storeSlug/orders/:id
// and POST /storefront/stores/:storeSlug/orders/:id/cancel.
// Returns a customer-facing order view (no admin-only fields like cost_price).
package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/customer"
	"github.com/mark8ly/marketplace-api/internal/giftcard"
	"github.com/mark8ly/marketplace-api/internal/media"
	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/orderdoc"
	"github.com/mark8ly/marketplace-api/internal/orderrefund"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/tax"
	wmpolicy "github.com/mark8ly/marketplace-api/internal/watermark"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
	"github.com/mark8ly/marketplace-api/pkg/bgwork"
)

// OrderDetailHandler serves the public order view for storefront
// customers and exposes self-service actions (cancel, request return).
type OrderDetailHandler struct {
	shippingSecrets carriersecrets.Store
	db              *gorm.DB
	orderRepo       order.Repository
	orderSvc        *order.Service       // optional — when nil, /cancel returns 503
	returnSvc       *order.ReturnService // optional — when nil, /returns returns 503
	returnRepo      order.ReturnRepository
	docMailer       *orderdoc.Service // optional — when nil, the cancel email is skipped
	// notify is an optional notification service. When set, customer-
	// initiated return requests emit notification.TypeReturnRequested so
	// admins see them in their bell just like admin-initiated ones.
	notify *notification.Service
	// artwork signs reads of buyer-supplied images against the PRIVATE
	// bucket (#966). Nil when no private bucket is configured, which is
	// also the only condition under which no artwork can exist.
	artwork media.SignedReadURLGenerator
	// refunds is an optional refund coordinator. When set, a paid order
	// is auto-refunded on customer self-cancel (spec §4). Nil-safe —
	// without it, self-cancel simply skips the refund step (pre-existing
	// behavior).
	refunds *orderrefund.Coordinator
	logger  *slog.Logger
}

// NewOrderDetailHandler constructs an OrderDetailHandler. orderSvc,
// returnSvc, returnRepo and docMailer are optional — passing nil disables
// the relevant routes.
func NewOrderDetailHandler(db *gorm.DB, orderRepo order.Repository, orderSvc *order.Service, docMailer *orderdoc.Service, logger *slog.Logger) *OrderDetailHandler {
	return &OrderDetailHandler{db: db, orderRepo: orderRepo, orderSvc: orderSvc, docMailer: docMailer, logger: logger}
}

// WithReturns attaches the return service + repository so the
// self-service return request route is enabled.
func (h *OrderDetailHandler) WithReturns(svc *order.ReturnService, repo order.ReturnRepository) *OrderDetailHandler {
	h.returnSvc = svc
	h.returnRepo = repo
	return h
}

// WithNotifier attaches the notification service so customer-initiated
// return requests fire admin bell entries (notification.TypeReturnRequested).
// Nil-safe; passing nil simply suppresses notifications on this path.
// WithArtwork wires the signer for buyer-supplied images (#966).
//
// Nil-safe: without it the buyer's order still shows which fields they
// filled in and that a photo was supplied, just no link to it. That is
// the same degradation a deployment with no private bucket gets, and it
// is honest rather than broken.
func (h *OrderDetailHandler) WithArtwork(s media.SignedReadURLGenerator) *OrderDetailHandler {
	h.artwork = s
	return h
}

func (h *OrderDetailHandler) WithNotifier(n *notification.Service) *OrderDetailHandler {
	h.notify = n
	return h
}

// WithRefunds attaches the refund coordinator so a paid order is
// auto-refunded when the customer self-cancels it (spec §4). Nil-safe —
// passing nil (or never calling this) simply skips the refund step.
func (h *OrderDetailHandler) WithRefunds(c *orderrefund.Coordinator) *OrderDetailHandler {
	h.refunds = c
	return h
}

// dispatchRefundEmail fires the refund-issued notification on a detached
// context, mirroring the admin path's dispatchRefundEmail
// (handlers/admin/orders.go). Before #169 a customer who self-cancelled a
// PAID order was refunded but only ever told the order was cancelled — the
// same customer got a different experience depending on who pressed the
// button.
//
// The order is re-read inside the goroutine rather than reusing the copy the
// handler loaded before refunding. Two reasons, and the second is the one
// that bites: the pre-refund row still reports the OLD refunded_amount, and
// adding res.Amount to it would OVER-report, because res.Amount includes the
// gift-card slice while orders.refunded_amount counts gateway money only.
// The admin path sidesteps both by passing its post-refund row.
func (h *OrderDetailHandler) dispatchRefundEmail(orderID uuid.UUID, refundAmount decimal.Decimal) {
	if h.docMailer == nil {
		return
	}
	bgwork.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		post, _, _, err := h.orderRepo.GetByID(ctx, h.db, orderID)
		if err != nil {
			h.logger.Warn("orderdoc: refund email skipped — could not re-read order for the running total",
				"order_id", orderID, "err", err)
			return
		}
		if err := h.docMailer.SendRefund(ctx, orderID, refundAmount, post.RefundedAmount); err != nil {
			h.logger.Warn("orderdoc: customer cancel refund email dispatch failed",
				"order_id", orderID, "err", err)
		}
	})
}

// storefrontOrderResponse is the customer-facing DTO.
type storefrontOrderResponse struct {
	DeliveryUpdate string `json:"delivery_update,omitempty"`
	ID             string `json:"id"`
	OrderNumber    string `json:"order_number"`
	Status         string `json:"status"`
	PaymentStatus  string `json:"payment_status"`
	// CustomerEmail is the email captured at checkout. Surfaced so the
	// invoice/receipt PDF (rendered by Next.js on the storefront) can
	// show the buyer's contact line in the bill-to block. Earlier this
	// field was never returned, leaving customer-rendered PDFs without
	// a contact email.
	CustomerEmail string `json:"customer_email"`
	CustomerName  string `json:"customer_name,omitempty"`
	Subtotal      string `json:"subtotal"`
	ShippingTotal string `json:"shipping_total"`
	TaxTotal      string `json:"tax_total"`
	// TaxInclusive: tax_total is inside the prices, shown not added (F153).
	TaxInclusive bool `json:"tax_inclusive"`
	// DiscountTotal is the sum of coupon + loyalty + manual discounts on
	// the order. Surfaced so customer-rendered PDFs can show the
	// discount line in the totals block (admin-rendered ones already
	// do via AdminOrder.discount_total).
	DiscountTotal string `json:"discount_total"`
	// GiftCardTotal is what gift cards paid; grand_total is already net of it.
	GiftCardTotal string `json:"gift_card_total"`
	GrandTotal    string `json:"grand_total"`
	// RefundedAmount surfaces partial + full refunds on the customer
	// account page. Always present (zero-value "0.00" when no refunds).
	RefundedAmount string `json:"refunded_amount"`
	// TaxLines is the per-jurisdiction breakdown of the tax_total.
	// India GST splits into CGST + SGST (intra-state) or IGST (inter-
	// state); flat-rate countries get a single VAT/GST line; TaxJar
	// returns state + county + city + special breakdowns. Empty when
	// the order pre-dates the persistence wiring.
	TaxLines        []storefrontTaxLineResponse   `json:"tax_lines"`
	CurrencyCode    string                        `json:"currency_code"`
	Items           []storefrontOrderItemResponse `json:"items"`
	ShippingAddress *storefrontAddressResponse    `json:"shipping_address"`
	BillingAddress  *storefrontAddressResponse    `json:"billing_address,omitempty"`
	Shipment        *storefrontShipmentResponse   `json:"shipment,omitempty"`
	// Shipments is every parcel on the order, oldest first. A multi-warehouse
	// order ships as more than one (#177), and the singular Shipment above
	// shows only the most recent — a customer reading it alone would silently
	// lose the other tracking numbers.
	//
	// Shipment is kept, unchanged, because apps/storefront reads it in seven
	// places including invoice rendering, and this service deploys
	// independently of that app. It is retired once nothing reads it.
	Shipments []storefrontShipmentResponse `json:"shipments"`
	Timeline  []storefrontTimelineEntry    `json:"timeline"`
	PlacedAt  string                       `json:"placed_at"`
}

// storefrontTaxLineResponse is the public view of one persisted
// order_tax_lines row.
type storefrontTaxLineResponse struct {
	Description string `json:"description"`
	// Rate is the fraction at full precision ("0.0825" = 8.25%), the same
	// contract as the admin order endpoint. Renderers multiply by 100.
	Rate         string `json:"rate"`
	Amount       string `json:"amount"`
	Jurisdiction string `json:"jurisdiction,omitempty"`
}

// storefrontShipmentResponse is the public view of a shipment. The
// label_url and carrier-internal ids are kept admin-only; customers
// get the tracking number + status only. DeliveredAt is surfaced once
// the shipment flips to "delivered" so receipt PDFs can stamp the
// real delivery moment instead of falling back to order.updated_at.
type storefrontShipmentResponse struct {
	Carrier           string `json:"carrier"`
	Service           string `json:"service,omitempty"`
	TrackingNumber    string `json:"tracking_number,omitempty"`
	TrackingURL       string `json:"tracking_url,omitempty"`
	Status            string `json:"status"`
	EstimatedDelivery string `json:"estimated_delivery,omitempty"`
	DeliveredAt       string `json:"delivered_at,omitempty"`
	ShippedAt         string `json:"shipped_at,omitempty"`
}

// storefrontTimelineEntry is one row in the customer-facing order
// timeline. Kind maps 1:1 to order_events.kind; description is a
// human-readable one-liner pulled from the payload when present.
type storefrontTimelineEntry struct {
	Kind           string `json:"kind"`
	Description    string `json:"description"`
	Status         string `json:"status,omitempty"`
	Carrier        string `json:"carrier,omitempty"`
	TrackingNumber string `json:"tracking_number,omitempty"`
	OccurredAt     string `json:"occurred_at"`
}

type storefrontOrderItemResponse struct {
	TitleSnapshot string `json:"title_snapshot"`
	SKUSnapshot   string `json:"sku_snapshot"`
	OptionSummary string `json:"option_summary,omitempty"`
	UnitPrice     string `json:"unit_price"`
	Quantity      int    `json:"quantity"`
	LineTotal     string `json:"line_total"`
	CurrencyCode  string `json:"currency_code"`
	ImageURL      string `json:"image_url,omitempty"`
	// Personalisation is what the buyer supplied for this line (#966).
	// Absent on every ordinary line, which is most of them.
	Personalisation []storefrontPersonalisationResponse `json:"personalisation,omitempty"`
}

// storefrontPersonalisationResponse is one answer, as the BUYER sees it
// on their own order (#966).
//
// Deliberately narrower than the merchant's view in
// internal/handlers/admin: no storage keys, no upload id, no crop
// rectangle. The buyer does not need them and this endpoint is reachable
// without being signed in — see the PreviewURL comment.
type storefrontPersonalisationResponse struct {
	FieldLabel string `json:"field_label"`
	Kind       string `json:"kind"`
	TextValue  string `json:"text_value,omitempty"`
	// TextStyle is the buyer's own font and colour choice, described
	// ("Script, Gold foil"). Empty when the field offered none.
	TextStyle string `json:"text_style,omitempty"`
	// HasArtwork says an image was supplied, without handing one over.
	HasArtwork bool `json:"has_artwork"`
	// PreviewURL is a short-lived signed GET, and is EMPTY unless the
	// caller is signed in and owns this order.
	//
	// This endpoint allows anonymous, store-scoped reads so the
	// post-checkout confirmation page works before anyone has an
	// account. Minting a URL for those callers would hand anybody who
	// learns an order id a link to a stranger's photograph — frequently
	// a photograph of their child. So the anonymous view gets
	// has_artwork and the field label, and nothing to click.
	PreviewURL string `json:"preview_url,omitempty"`
}

type storefrontAddressResponse struct {
	Name        string `json:"name"`
	Line1       string `json:"line1"`
	Line2       string `json:"line2,omitempty"`
	City        string `json:"city"`
	Region      string `json:"region,omitempty"`
	PostalCode  string `json:"postal_code,omitempty"`
	CountryCode string `json:"country_code"`
	Phone       string `json:"phone,omitempty"`
}

// GetOrder handles GET /storefront/stores/:storeSlug/orders/:id.
// resolveCallerCustomer identifies which customer a storefront order request is
// acting for, so reads/writes can be scoped to that customer. It prefers a
// logged-in session profile (CustomerProfileKey, set by the optional
// customer-auth middleware); failing that, a trusted backend caller, already
// authenticated by the storefront key, may act for a verified customer via the
// X-Customer-Email header. ok=false means no customer is identifiable (e.g.
// the post-checkout confirmation view), which stays store-scoped only.
func resolveCallerCustomer(c *gin.Context) (profileID, email string, ok bool) {
	if pv, exists := c.Get(CustomerProfileKey); exists {
		if p, _ := pv.(*customer.CustomerProfile); p != nil {
			return p.ID.String(), p.Email, true
		}
	}
	if e := strings.TrimSpace(c.GetHeader("X-Customer-Email")); e != "" {
		return "", e, true
	}
	return "", "", false
}

// orderMatchesCaller reports whether order o belongs to the resolved caller —
// by customer profile id (logged-in) or by email (trusted backend call).
func orderMatchesCaller(o *order.Order, profileID, email string) bool {
	if profileID != "" {
		if o.CustomerID != nil {
			return o.CustomerID.String() == profileID
		}
		// A guest order placed with the shopper's sign-in email is theirs too.
		return email != "" && strings.EqualFold(strings.TrimSpace(o.CustomerEmail), strings.TrimSpace(email))
	}
	if email != "" {
		return strings.EqualFold(strings.TrimSpace(o.CustomerEmail), email)
	}
	return false
}

func (h *OrderDetailHandler) GetOrder(c *gin.Context) {
	storeVal, _ := c.Get("store")
	store, _ := storeVal.(*stores.Store)
	if store == nil {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
			"error": "store_not_found", "message": "store not found",
		})
		return
	}

	idStr := c.Param("id")
	orderID, err := uuid.Parse(idStr)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "invalid_id", "message": "invalid order ID",
		})
		return
	}

	o, items, addrs, err := h.orderRepo.GetByID(c.Request.Context(), h.db, orderID)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
			"error": "not_found", "message": "order not found",
		})
		return
	}

	// Verify order belongs to this store.
	if o.StoreID.String() != store.ID {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
			"error": "not_found", "message": "order not found",
		})
		return
	}

	// Scope to the requesting customer: a logged-in customer or a trusted
	// backend caller (acting for a verified customer via X-Customer-Email) may only
	// read THEIR own order. Anonymous storefront-key reads (the post-checkout
	// confirmation view) stay store-scoped. Same not_found on a mismatch so an
	// order id can't be probed for existence.
	pid, email, identified := resolveCallerCustomer(c)
	if identified && !orderMatchesCaller(o, pid, email) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
			"error": "not_found", "message": "order not found",
		})
		return
	}

	// Whether this caller may be handed a LINK to the buyer's artwork, as
	// opposed to merely being told it exists (#966).
	//
	// A session-backed customer profile only — deliberately NOT the
	// X-Customer-Email path. That header is an assertion made by a caller
	// holding the shared storefront key, and the shared key is not a
	// per-customer credential; treating it as proof of identity would let
	// anyone with it name any address and collect that person's
	// photographs. Reading the order's text is already permitted on that
	// basis and stays so; a signed URL to an image of someone's child is
	// a higher bar.
	artworkOwner := pid != "" && orderMatchesCaller(o, pid, "")

	wm, ok := loadWatermarkPolicy(c, h.db, store, h.logger)
	if !ok {
		return
	}
	urls := itemImageURLs(items)
	if err := wmpolicy.RewriteOriginals(c.Request.Context(), h.db, wm, store.ID, urls); err != nil {
		respondInternal(c, h.logger, err)
		return
	}
	setItemImageURLs(items, urls)

	shipment := h.loadShipment(c.Request.Context(), orderID)
	timeline := h.loadTimeline(c.Request.Context(), orderID)
	taxLines := h.loadTaxLines(c.Request.Context(), orderID)

	resp := mapOrderToStorefrontResponse(o, items, addrs)
	resp.GiftCardTotal = "0.00"
	if gc, gErr := giftcard.RedeemedForOrder(c.Request.Context(), h.db, orderID); gErr == nil {
		resp.GiftCardTotal = gc.StringFixed(2)
	} else {
		h.logger.Warn("storefront order: gift card total unreadable", "order_id", orderID, "err", gErr)
	}

	// What the buyer supplied, on their own order (#966). A read failure
	// does not fail the page: they came to see the order, and the
	// delivery status matters more than a thumbnail.
	if rows, pErr := order.ListPersonalisationsForOrder(c.Request.Context(), h.db, orderID); pErr != nil {
		h.logger.Warn("storefront order: personalisation unreadable",
			"order_id", orderID, "err", pErr)
	} else {
		attachStorefrontPersonalisation(
			c.Request.Context(), &resp, items, rows, h.artwork, artworkOwner, h.logger)
	}

	if c.Query("delivery") == "1" {
		c.Header("Cache-Control", "private, no-store")
		resp.DeliveryUpdate = h.easyshipUpdate(c.Request.Context(), store, o)
	}
	resp.Shipment = shipment
	resp.Shipments = h.loadShipments(c.Request.Context(), orderID)
	resp.Timeline = timeline
	resp.useSelectedCourier(o.ShippingService)
	resp.TaxLines = taxLines
	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// loadTaxLines fetches the persisted per-jurisdiction tax breakdown.
// Returns empty (non-nil) on miss so the JSON is `[]` rather than null.
func (h *OrderDetailHandler) loadTaxLines(ctx context.Context, orderID uuid.UUID) []storefrontTaxLineResponse {
	repo := tax.NewRepository()
	rows, err := repo.GetTaxLines(ctx, h.db, orderID)
	if err != nil {
		h.logger.Warn("storefront order: load tax lines", "err", err, "order_id", orderID)
		return []storefrontTaxLineResponse{}
	}
	out := make([]storefrontTaxLineResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, storefrontTaxLineResponse{
			Description:  r.Description,
			Rate:         r.Rate.String(),
			Amount:       r.Amount.StringFixed(2),
			Jurisdiction: r.Jurisdiction,
		})
	}
	return out
}

type shipmentRow struct {
	// Real DB columns: shipments has `carrier` (not `provider`) and no
	// `service` column at all — service level is kept in-memory on the
	// canonical shipping.Shipment model (gorm:"-"). Earlier this struct
	// queried non-existent columns and silently returned nil, which made
	// every customer-side receipt download return 409 not_delivered.
	//
	// DeliveredAt + ShippedAt are written by the admin shipment status
	// handler when the row transitions to delivered/in_transit and read
	// here so the receipt PDF can stamp the real delivery moment rather
	// than falling back to order.updated_at as a proxy.
	Carrier           string  `gorm:"column:carrier"`
	TrackingNumber    string  `gorm:"column:tracking_number"`
	CourierName       *string `gorm:"column:courier_name"`
	TrackingURL       *string `gorm:"column:tracking_url"`
	Status            string  `gorm:"column:status"`
	EstimatedDelivery *string `gorm:"column:estimated_delivery"`
	ShippedAt         *string `gorm:"column:shipped_at"`
	DeliveredAt       *string `gorm:"column:delivered_at"`
}

func (r shipmentRow) TableName() string { return "shipments" }

func (h *OrderDetailHandler) loadShipment(ctx context.Context, orderID uuid.UUID) *storefrontShipmentResponse {
	var row shipmentRow
	err := h.db.WithContext(ctx).
		Table("shipments").
		Select("carrier", "courier_name", "tracking_url", "tracking_number", "status", "estimated_delivery", "shipped_at", "delivered_at").
		Where("order_id = ?", orderID).
		Order("created_at DESC").
		Limit(1).
		Scan(&row).Error
	if err != nil || row.Carrier == "" {
		return nil
	}
	resp := shipmentResponseFrom(row)
	return &resp
}

// shipmentResponseFrom maps a raw shipments row onto the public DTO. Shared
// by loadShipment (most recent parcel) and loadShipments (every parcel) so
// the field mapping can't drift between the two.
func shipmentResponseFrom(row shipmentRow) storefrontShipmentResponse {
	resp := storefrontShipmentResponse{
		Carrier: row.Carrier,
		// Service level isn't persisted, so we leave it empty on the
		// public DTO — the customer card already reads "Standard delivery"
		// from the order's chosen shipping_service.
		TrackingNumber: row.TrackingNumber,
		Status:         row.Status,
	}
	if row.CourierName != nil && *row.CourierName != "" {
		resp.Carrier = *row.CourierName // own courier: show its name, not "own"
	}
	if row.Carrier == "shippit" {
		resp.TrackingURL = shipping.ShippitTrackingURL(row.TrackingNumber)
	} else if row.TrackingURL != nil && strings.HasPrefix(*row.TrackingURL, "https://") {
		resp.TrackingURL = *row.TrackingURL
	}
	if row.EstimatedDelivery != nil {
		resp.EstimatedDelivery = *row.EstimatedDelivery
	}
	if row.ShippedAt != nil {
		resp.ShippedAt = *row.ShippedAt
	}
	if row.DeliveredAt != nil {
		resp.DeliveredAt = *row.DeliveredAt
	}
	return resp
}

// loadShipments returns every shipment on the order, oldest first.
//
// Ordered ASCENDING by created_at so a parcel keeps its position as later
// ones are added — a customer who bookmarked "parcel 1" should not find it
// renumbered. loadShipment's DESC + Limit(1) is left alone: it answers a
// different question (the most recent parcel) that the singular field still
// promises.
//
// A read failure yields an empty list rather than an error: the order page
// must still render without its tracking numbers, exactly as loadShipment
// already degrades.
func (h *OrderDetailHandler) loadShipments(ctx context.Context, orderID uuid.UUID) []storefrontShipmentResponse {
	var rows []shipmentRow
	err := h.db.WithContext(ctx).
		Table("shipments").
		Select("carrier", "courier_name", "tracking_url", "tracking_number", "status", "estimated_delivery", "shipped_at", "delivered_at").
		Where("order_id = ?", orderID).
		Order("created_at ASC, id ASC").
		Scan(&rows).Error
	if err != nil {
		if h.logger != nil {
			h.logger.Error("storefront: load shipments", "order_id", orderID, "err", err)
		}
		return nil
	}

	out := make([]storefrontShipmentResponse, 0, len(rows))
	for _, row := range rows {
		if row.Carrier == "" {
			continue
		}
		out = append(out, shipmentResponseFrom(row))
	}
	return out
}

type timelineRow struct {
	Kind      string `gorm:"column:kind"`
	Payload   []byte `gorm:"column:payload"`
	CreatedAt string `gorm:"column:created_at"`
}

func (timelineRow) TableName() string { return "order_events" }

// customerHiddenEventKinds are order_events kinds that carry operational
// signal for the merchant only and must never appear on the buyer-facing
// storefront timeline. loadTimeline filters them out at the query level so
// a new admin-only kind can't leak just by being written to order_events.
var customerHiddenEventKinds = []string{
	string(order.EventKindPickupFailed),
	string(order.EventKindGiftCardCreditSkipped),
	string(order.EventKindFulfillmentReopened),
}

func (h *OrderDetailHandler) loadTimeline(ctx context.Context, orderID uuid.UUID) []storefrontTimelineEntry {
	var rows []timelineRow
	if err := h.db.WithContext(ctx).
		Table("order_events").
		Select("kind", "payload", "to_char(created_at, 'YYYY-MM-DD\"T\"HH24:MI:SS\"Z\"') AS created_at").
		Where("order_id = ?", orderID).
		Where("kind NOT IN ?", customerHiddenEventKinds).
		Order("created_at ASC").
		Find(&rows).Error; err != nil {
		return []storefrontTimelineEntry{}
	}

	live, fulfilledNow := h.timelineContext(ctx, orderID)

	out := make([]storefrontTimelineEntry, 0, len(rows))
	for _, r := range rows {
		if !timelineEntryStillTrue(r.Kind, r.Payload, live, fulfilledNow) {
			continue
		}
		entry := storefrontTimelineEntry{
			Kind:       r.Kind,
			OccurredAt: r.CreatedAt,
		}
		// Best-effort enrichment — shipment events carry extra fields,
		// others have simpler payloads. We only surface what the UI
		// actually renders; unknown payloads are left as bare entries.
		var raw map[string]any
		_ = json.Unmarshal(r.Payload, &raw)
		if raw != nil {
			if s, ok := raw["description"].(string); ok {
				entry.Description = s
			}
			if s, ok := raw["status"].(string); ok {
				entry.Status = s
			}
			if s, ok := raw["carrier"].(string); ok {
				entry.Carrier = s
			}
			if s, ok := raw["tracking_number"].(string); ok {
				entry.TrackingNumber = s
			}
		}
		if entry.Description == "" && r.Kind == "status_changed" {
			to, _ := raw["to"].(string)
			entry.Description = statusChangedDescription(to)
		}
		if entry.Description == "" {
			entry.Description = defaultTimelineDescription(r.Kind)
		}
		out = append(out, entry)
	}
	return out
}

// timelineContext returns the order's shipments that still stand (not
// cancelled at the carrier, not removed) and whether the order is still
// fulfilled. On a query error it returns nil, true, which shows every event,
// the behaviour before this filter existed.
func (h *OrderDetailHandler) timelineContext(ctx context.Context, orderID uuid.UUID) (map[string]bool, bool) {
	var ids []string
	if err := h.db.WithContext(ctx).Table("shipments").
		Where("order_id = ? AND NOT (cancel_action = 'cancel_forward' AND cancel_status = 'succeeded')", orderID).
		Pluck("id::text", &ids).Error; err != nil {
		return nil, true
	}
	live := make(map[string]bool, len(ids))
	for _, id := range ids {
		live[id] = true
	}
	var o struct {
		Status            string
		FulfillmentStatus string
	}
	if err := h.db.WithContext(ctx).Table("orders").Select("status, fulfillment_status").
		Where("id = ?", orderID).Take(&o).Error; err != nil {
		return live, true
	}
	return live, o.Status == "fulfilled" || o.FulfillmentStatus != "unfulfilled"
}

// timelineEntryStillTrue drops buyer timeline events that a later change
// undid (F76): label and pickup events for a shipment that was cancelled
// before pickup or removed, and "fulfilled" once a cancel reopened the
// order. Without this a buyer saw "Latest: Label created" for an order
// with nothing on its way. live == nil means "unknown, keep everything".
func timelineEntryStillTrue(kind string, payload []byte, live map[string]bool, fulfilledNow bool) bool {
	switch order.EventKind(kind) {
	case order.EventKindFulfilled, order.EventKindPartiallyFulfilled:
		return fulfilledNow
	case order.EventKindShipmentCreated, order.EventKindPickupScheduled:
		if live == nil {
			return true
		}
		var p struct {
			ShipmentID string `json:"shipment_id"`
		}
		if json.Unmarshal(payload, &p) != nil || p.ShipmentID == "" {
			return true
		}
		return live[p.ShipmentID]
	}
	return true
}

// statusChangedDescription names the status an order moved to, so the
// shopper sees "Order confirmed." rather than "Order status updated.".
func statusChangedDescription(to string) string {
	switch to {
	case "confirmed":
		return "Order confirmed."
	case "fulfilled":
		return "Order fulfilled."
	case "cancelled":
		return "Order cancelled."
	}
	return ""
}

// defaultTimelineDescription is a fallback label for events whose payload
// doesn't carry a pre-formatted description (older rows, returns, etc.).
func defaultTimelineDescription(kind string) string {
	switch kind {
	case "created":
		return "Order placed."
	case "status_changed":
		return "Order status updated."
	case "payment_recorded":
		return "Payment received."
	case "fulfilled":
		return "Order fulfilled."
	case "partially_fulfilled":
		return "Part of your order has shipped."
	case "cancelled":
		return "Order cancelled."
	case "refunded":
		return "Order refunded."
	case "shipment_created":
		return "Shipping label created."
	case "shipment_in_transit":
		return "Package is on its way."
	case "shipment_out_for_delivery":
		return "Out for delivery."
	case "shipment_delivered":
		return "Package delivered."
	case "shipment_exception":
		return "Delivery exception."
	default:
		return kind
	}
}

// buyerArtworkTTL is how long a buyer's own preview link lives.
//
// Short, for the same reason the merchant's is (#968): it is a signed URL
// to a private object that is usually a photograph of a person, and it
// should stop working long before it could be forwarded or logged.
const buyerArtworkTTL = 10 * time.Minute

// attachStorefrontPersonalisation hangs the buyer's own answers onto the
// matching lines (#966).
//
// `signer` is nil, or `owner` false, for a caller who may read this order
// but is not provably the customer it belongs to. Those callers get the
// label and has_artwork; they do not get a link. See
// storefrontPersonalisationResponse.PreviewURL.
func attachStorefrontPersonalisation(
	ctx context.Context,
	resp *storefrontOrderResponse,
	items []order.OrderItem,
	rows []order.ItemPersonalisation,
	signer media.SignedReadURLGenerator,
	owner bool,
	logger *slog.Logger,
) {
	if len(rows) == 0 {
		return
	}
	byItem := make(map[string][]order.ItemPersonalisation, len(rows))
	for _, r := range rows {
		byItem[r.OrderItemID.String()] = append(byItem[r.OrderItemID.String()], r)
	}

	for i := range items {
		if i >= len(resp.Items) {
			break
		}
		for _, r := range byItem[items[i].ID.String()] {
			entry := storefrontPersonalisationResponse{
				FieldLabel: r.FieldLabel,
				Kind:       r.Kind,
				HasArtwork: r.HasArtwork(),
			}
			if r.TextValue != nil {
				entry.TextValue = *r.TextValue
			}
			entry.TextStyle = product.DescribeTextStyle(r.TextFont, r.TextColourLabel)
			if entry.HasArtwork && owner && signer != nil {
				// Prefer the preview the buyer cropped; fall back to the
				// original when they never cropped. Never hand over the
				// original when a preview exists — it is the print
				// source and can be very large.
				key := *r.StorageKeyOriginal
				if r.StorageKey != nil && *r.StorageKey != "" {
					key = *r.StorageKey
				}
				url, _, err := signer.SignedReadURL(ctx, key, buyerArtworkTTL)
				if err != nil {
					// Their order still renders. A missing thumbnail is
					// not a reason to fail the page they came to read.
					if logger != nil {
						logger.Warn("storefront order: artwork preview not signed", "err", err)
					}
				} else {
					entry.PreviewURL = url
				}
			}
			resp.Items[i].Personalisation = append(resp.Items[i].Personalisation, entry)
		}
	}
}

func mapOrderToStorefrontResponse(o *order.Order, items []order.OrderItem, addrs []order.OrderAddress) storefrontOrderResponse {
	respItems := make([]storefrontOrderItemResponse, 0, len(items))
	for _, it := range items {
		ri := storefrontOrderItemResponse{
			TitleSnapshot: it.TitleSnapshot,
			SKUSnapshot:   it.SKUSnapshot,
			UnitPrice:     it.UnitPrice.StringFixed(2),
			Quantity:      it.Quantity,
			LineTotal:     it.LineTotal.StringFixed(2),
			CurrencyCode:  it.CurrencyCode,
		}
		if it.OptionSummary != nil {
			ri.OptionSummary = *it.OptionSummary
		}
		if it.ImageURL != nil {
			ri.ImageURL = *it.ImageURL
		}
		respItems = append(respItems, ri)
	}

	var shippingAddr, billingAddr *storefrontAddressResponse
	for _, a := range addrs {
		mapped := &storefrontAddressResponse{
			Name:        a.Name,
			Line1:       a.Line1,
			Line2:       derefStr(a.Line2),
			City:        a.City,
			Region:      derefStr(a.Region),
			PostalCode:  derefStr(a.PostalCode),
			CountryCode: a.CountryCode,
			Phone:       derefStr(a.Phone),
		}
		switch a.Kind {
		case "shipping":
			shippingAddr = mapped
		case "billing":
			billingAddr = mapped
		}
	}
	// If the order only has a single shipping address (most checkouts
	// reuse it as the billing address) leave billing nil — the PDF
	// builders fall back to the shipping address when bill_to is unset.

	customerName := ""
	if o.CustomerName != nil {
		customerName = *o.CustomerName
	}

	return storefrontOrderResponse{
		ID:              o.ID.String(),
		OrderNumber:     o.OrderNumber,
		Status:          string(o.Status),
		PaymentStatus:   string(o.PaymentStatus),
		CustomerEmail:   o.CustomerEmail,
		CustomerName:    customerName,
		Subtotal:        o.Subtotal.StringFixed(2),
		ShippingTotal:   decimalStr(o.ShippingTotal),
		TaxTotal:        decimalStr(o.TaxTotal),
		TaxInclusive:    o.TaxInclusive,
		DiscountTotal:   decimalStr(o.DiscountTotal),
		GrandTotal:      o.GrandTotal.StringFixed(2),
		RefundedAmount:  o.RefundedAmount.StringFixed(2),
		CurrencyCode:    o.CurrencyCode,
		Items:           respItems,
		ShippingAddress: shippingAddr,
		BillingAddress:  billingAddr,
		PlacedAt:        o.CreatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func decimalStr(d decimal.Decimal) string {
	if d.IsZero() {
		return "0.00"
	}
	return d.StringFixed(2)
}

// ─────────────────────────────────────────────────────────────────────────
// Self-service cancel
// ─────────────────────────────────────────────────────────────────────────

// CancelRequest is the wire body for POST /storefront/.../orders/:id/cancel.
// Reason is optional — when empty we substitute a generic copy so the
// merchant always sees something in the order_events row.
type CancelRequest struct {
	Reason string `json:"reason"`
}

// Cancel handles POST /storefront/stores/:storeSlug/orders/:id/cancel.
//
// Authn: requires the customer session cookie (OptionalCustomerAuth must
// have populated CustomerProfileKey on the Gin context).
// Authz: the order must belong to the same customer profile + same store.
// Lifecycle guards: same as the admin path (status machine in
// order.Service rejects fulfilled, plus we bounce shipment-in-flight here).
func (h *OrderDetailHandler) Cancel(c *gin.Context) {
	if h.orderSvc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":   "service_unavailable",
			"message": "Self-service cancel is not configured for this deployment.",
		})
		return
	}

	storeVal, _ := c.Get("store")
	store, _ := storeVal.(*stores.Store)
	if store == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "store_not_found", "message": "store not found"})
		return
	}

	profileVal, exists := c.Get(CustomerProfileKey)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized", "message": "Sign in to cancel an order."})
		return
	}
	profile, ok := profileVal.(*customer.CustomerProfile)
	if !ok || profile == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized", "message": "Sign in to cancel an order."})
		return
	}

	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_id", "message": "invalid order id"})
		return
	}

	// Load + scope the order to the signed-in customer + this store. We
	// deliberately return the same not_found shape for "wrong customer"
	// and "wrong store" so the endpoint doesn't double as an order-id
	// existence oracle.
	o, _, _, err := h.orderRepo.GetByID(c.Request.Context(), h.db, orderID)
	if err != nil || o == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found", "message": "order not found"})
		return
	}
	if o.StoreID.String() != store.ID || !orderMatchesCaller(o, profile.ID.String(), profile.Email) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found", "message": "order not found"})
		return
	}

	// Shipment guard — the customer cannot self-cancel once the merchant
	// has cut a shipping label, regardless of whether the parcel is
	// physically moving yet. From that moment the right operation is a
	// return + refund, not a cancellation.
	var shipCount int64
	if err := h.db.WithContext(c.Request.Context()).
		Table("shipments").
		Where("order_id = ?", orderID).
		Count(&shipCount).Error; err == nil && shipCount > 0 {
		c.JSON(http.StatusConflict, gin.H{
			"error":   "shipment_in_flight",
			"message": "Your order has already been picked up for delivery — please reply to your order confirmation email to arrange a return and refund.",
		})
		return
	}

	var req CancelRequest
	_ = c.ShouldBindJSON(&req)
	if req.Reason == "" {
		req.Reason = "Cancelled by customer"
	}

	if err := h.orderSvc.Cancel(c.Request.Context(), nil, orderID, req.Reason); err != nil {
		// Status-machine guard inside service.Cancel returns
		// apperrors.InvalidTransition for non-cancellable states; map to 409.
		if errors.Is(err, apperrors.ErrInvalidTransition) {
			c.JSON(http.StatusConflict, gin.H{
				"error":   "not_cancellable",
				"message": "This order is not in a state where it can be cancelled.",
			})
			return
		}
		h.logger.Error("storefront cancel: service error", "err", err, "order_id", orderID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "Could not cancel the order. Please try again."})
		return
	}

	// Auto-refund a paid order on cancellation (spec §4). Best-effort: a
	// gateway blip leaves the order cancelled + a pending ledger row for the
	// sweeper, so the customer is never blocked on the cancel response.
	if h.refunds != nil && o.PaymentStatus == string(order.PaymentStatusPaid) {
		res, rerr := h.refunds.Refund(c.Request.Context(), orderrefund.RefundCommand{
			OrderID: orderID, Amount: nil, Reason: "order cancelled", Actor: "customer", ScopeID: "cancel",
		})
		switch {
		case rerr != nil:
			// A gateway blip leaves a pending ledger row for the sweeper, so
			// the money has NOT moved yet. Deliberately no refund email here:
			// telling a customer they have been refunded when the refund is
			// still queued is worse than telling them nothing (#169).
			h.logger.Warn("cancel auto-refund deferred", "order_id", orderID, "err", rerr)
		case res.AlreadyDone:
			// Idempotent replay of a refund that already happened — the email
			// went out the first time.
		case res.Amount.IsPositive():
			h.dispatchRefundEmail(orderID, res.Amount)
		}
	}

	// Fire the in-app notification so the admin bell picks up a customer
	// self-cancel exactly like an admin-initiated one. Nil-safe — we skip
	// silently if the notifier wasn't wired.
	cancelMsg := "Order " + o.OrderNumber + " was cancelled."
	resourceType := "order"
	notification.Emit(c.Request.Context(), h.notify, h.logger, notification.Notification{
		TenantID:     o.TenantID,
		StoreID:      o.StoreID,
		Type:         notification.TypeOrderCancelled,
		Title:        "Order cancelled",
		Message:      &cancelMsg,
		ResourceType: &resourceType,
		ResourceID:   &o.ID,
	})

	// Fire the cancellation email on a detached context — same fire-and-
	// forget contract as the admin path. byCustomer=true switches the
	// email copy to the self-service tone.
	if h.docMailer != nil {
		bgwork.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := h.docMailer.SendCancellation(ctx, orderID, req.Reason, true); err != nil {
				h.logger.Warn("orderdoc: customer cancel email dispatch failed",
					"order_id", orderID, "err", err)
			}
		})
	}

	c.JSON(http.StatusOK, gin.H{"cancelled": true, "order_id": orderID.String()})
}

// A Shippit booking must match the selected courier. Keep the provider
// identifier for dispatch but use the courier on the buyer's order.
func (r *storefrontOrderResponse) useSelectedCourier(selection *string) {
	courier := "Delivery"
	if selection != nil {
		if provider, id, _, err := shipping.DecodeSelection(*selection); err == nil && provider == "shippit" && id != "" {
			courier = id
		}
	}
	replace := func(name *string) {
		switch *name {
		case "shippit":
			*name = courier
		case "easyship":
			*name = "Delivery"
		}
	}
	if r.Shipment != nil {
		replace(&r.Shipment.Carrier)
	}
	for i := range r.Shipments {
		replace(&r.Shipments[i].Carrier)
	}
	for i := range r.Timeline {
		replace(&r.Timeline[i].Carrier)
	}
}
