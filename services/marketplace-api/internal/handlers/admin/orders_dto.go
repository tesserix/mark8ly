package admin

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/order"
)

// -----------------------------------------------------------------------------
// Orders — list query
// -----------------------------------------------------------------------------

// ListOrdersQuery is the parsed query string for GET /admin/stores/:storeId/orders.
type ListOrdersQuery struct {
	Status        string `form:"status"`         // optional filter; matches orders.status
	PaymentStatus string `form:"payment_status"` // optional filter
	Channel       string `form:"channel" binding:"omitempty,oneof=online in_store"`
	// Search is a free-text query across order_number + customer_name +
	// customer_email. ILIKE match inside the repo layer so partial typed
	// input (first chars of an order number, a customer domain, etc.)
	// produces useful matches without pressing Enter.
	Search   string `form:"search"`
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
}

// Defaults sets sensible page / page_size defaults.
func (q *ListOrdersQuery) Defaults() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 || q.PageSize > 200 {
		q.PageSize = 50
	}
}

// -----------------------------------------------------------------------------
// Orders — request bodies
// -----------------------------------------------------------------------------

// CreateOrderItemRequest is one line item on a CreateOrderRequest. Used by
// admin order creation (rare; storefront checkout uses a separate flow in M5).
type CreateOrderItemRequest struct {
	ProductID     *string         `json:"product_id"`
	VariantID     *string         `json:"variant_id"`
	TitleSnapshot string          `json:"title_snapshot" binding:"required"`
	SKUSnapshot   string          `json:"sku_snapshot"   binding:"required"`
	OptionSummary *string         `json:"option_summary"`
	UnitPrice     decimal.Decimal `json:"unit_price"     binding:"required"`
	Quantity      int             `json:"quantity"       binding:"required,min=1"`
	LineTotal     decimal.Decimal `json:"line_total"     binding:"required"`
	CurrencyCode  string          `json:"currency_code"  binding:"required,len=3"`
	ImageURL      *string         `json:"image_url"`
}

// AddressRequest is a single shipping/billing address line.
type AddressRequest struct {
	Name        string  `json:"name"         binding:"required"`
	Line1       string  `json:"line1"        binding:"required"`
	Line2       *string `json:"line2"`
	City        string  `json:"city"         binding:"required"`
	Region      *string `json:"region"`
	PostalCode  *string `json:"postal_code"`
	CountryCode string  `json:"country_code" binding:"required,len=2"`
	Phone       *string `json:"phone"`
}

// CreateOrderRequest is the wire body for POST /admin/stores/:storeId/orders.
type CreateOrderRequest struct {
	IdempotencyKey string                   `json:"idempotency_key" binding:"required"`
	CustomerEmail  string                   `json:"customer_email"  binding:"required,email"`
	CustomerName   *string                  `json:"customer_name"`
	CustomerID     *string                  `json:"customer_id"`
	Items          []CreateOrderItemRequest `json:"items"           binding:"required,min=1"`
	Shipping       AddressRequest           `json:"shipping"        binding:"required"`
	Billing        AddressRequest           `json:"billing"         binding:"required"`
	Subtotal       decimal.Decimal          `json:"subtotal"        binding:"required"`
	ShippingTotal  decimal.Decimal          `json:"shipping_total"`
	TaxTotal       decimal.Decimal          `json:"tax_total"`
	DiscountTotal  decimal.Decimal          `json:"discount_total"`
	GrandTotal     decimal.Decimal          `json:"grand_total"     binding:"required"`
	CurrencyCode   string                   `json:"currency_code"   binding:"required,len=3"`
	Notes          *string                  `json:"notes"`
	// TaxInclusive: the caller's tax_total is inside its prices and
	// grand_total does not add it (VAT/GST countries, F153).
	TaxInclusive bool `json:"tax_inclusive"`
}

// ConfirmOrderRequest carries optional payment status change.
type ConfirmOrderRequest struct {
	PaymentStatus *string `json:"payment_status"` // optional; one of order.PaymentStatus values
	Reason        string  `json:"reason"`
}

// CancelOrderRequest captures the cancellation reason for the audit log.
type CancelOrderRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// RefundOrderRequest is the wire body for POST /admin/stores/:storeId/orders/:id/refund.
// Money movement now goes through orderrefund.Coordinator, which derives
// the resulting payment_status from the amount rather than trusting the
// caller — see OrdersHandler.Refund.
type RefundOrderRequest struct {
	Amount *decimal.Decimal `json:"amount"` // omit ⇒ full remaining balance
	// RefundRequestID is REQUIRED. It is the idempotency scope passed
	// straight through to orderrefund.Coordinator as ScopeID: a stable
	// UUID the admin UI generates once per refund attempt (charset
	// [A-Za-z0-9_-]) and reuses verbatim on retry, so a client that times
	// out and resubmits the same logical refund lands on the coordinator's
	// AlreadyDone path instead of triggering a second real gateway refund.
	// There is deliberately no server-generated fallback — a fresh UUID
	// per request would defeat retry-safety.
	RefundRequestID string `json:"refund_request_id"`
	Reason          string `json:"reason"`
	// PaymentStatus is deprecated: the coordinator derives partial vs full
	// from the amount. Retained on the wire so older clients don't fail
	// binding; the value is ignored.
	PaymentStatus string `json:"payment_status,omitempty"`
}

// -----------------------------------------------------------------------------
// Orders — response shapes
// -----------------------------------------------------------------------------

// AdminOrderItemResponse is a single line item in an order response.
type AdminOrderItemResponse struct {
	ID            string          `json:"id"`
	ProductID     *string         `json:"product_id,omitempty"`
	VariantID     *string         `json:"variant_id,omitempty"`
	TitleSnapshot string          `json:"title_snapshot"`
	SKUSnapshot   string          `json:"sku_snapshot"`
	OptionSummary *string         `json:"option_summary,omitempty"`
	UnitPrice     decimal.Decimal `json:"unit_price"`
	Quantity      int             `json:"quantity"`
	LineTotal     decimal.Decimal `json:"line_total"`
	CurrencyCode  string          `json:"currency_code"`
	// Personalisation is what the buyer supplied for this line (#968).
	// Absent on every ordinary line, which is most of them.
	Personalisation []AdminPersonalisationResponse `json:"personalisation,omitempty"`
}

// AdminAddressResponse renders an OrderAddress.
type AdminAddressResponse struct {
	Kind        string  `json:"kind"`
	Name        string  `json:"name"`
	Line1       string  `json:"line1"`
	Line2       *string `json:"line2,omitempty"`
	City        string  `json:"city"`
	Region      *string `json:"region,omitempty"`
	PostalCode  *string `json:"postal_code,omitempty"`
	CountryCode string  `json:"country_code"`
	Phone       *string `json:"phone,omitempty"`
}

// AdminOrderResponse is the canonical wire shape for a single order.
type AdminOrderResponse struct {
	ID                string          `json:"id"`
	TenantID          string          `json:"tenant_id"`
	StoreID           string          `json:"store_id"`
	OrderNumber       string          `json:"order_number"`
	IdempotencyKey    string          `json:"idempotency_key"`
	CustomerEmail     string          `json:"customer_email"`
	CustomerName      *string         `json:"customer_name,omitempty"`
	Status            string          `json:"status"`
	PaymentStatus     string          `json:"payment_status"`
	FulfillmentStatus string          `json:"fulfillment_status"`
	Subtotal          decimal.Decimal `json:"subtotal"`
	ShippingTotal     decimal.Decimal `json:"shipping_total"`
	TaxTotal          decimal.Decimal `json:"tax_total"`
	// TaxInclusive: tax_total is inside the prices (VAT/GST countries),
	// shown as "Includes GST" and not part of grand_total's sum.
	TaxInclusive bool `json:"tax_inclusive"`
	// TaxLines is the per-jurisdiction breakdown (CGST/SGST/IGST for
	// India, VAT for flat-rate countries, state+county+city for TaxJar).
	// Populated by single-order Get handler; List leaves it nil to keep
	// the page payload tight.
	TaxLines      []AdminOrderTaxLineResponse `json:"tax_lines,omitempty"`
	DiscountTotal decimal.Decimal             `json:"discount_total"`
	// GiftCardTotal is what gift cards paid; grand_total is already net of it.
	// Detail view only (zero in lists).
	GiftCardTotal  decimal.Decimal `json:"gift_card_total"`
	GrandTotal     decimal.Decimal `json:"grand_total"`
	RefundedAmount decimal.Decimal `json:"refunded_amount"`
	CurrencyCode   string          `json:"currency_code"`
	// ShippingService / ShippingCarrier are the customer's checkout choice
	// — captured so the admin "Approve & generate label" panel can default
	// to what the buyer paid for. Empty for orders pre-dating migration 82.
	ShippingService *string `json:"shipping_service,omitempty"`
	ShippingCarrier *string `json:"shipping_carrier,omitempty"`
	// The seller's own delivery option the buyer picked (own orders only).
	ShippingOptionName     *string `json:"shipping_option_name,omitempty"`
	ShippingOptionEstimate *string `json:"shipping_option_estimate,omitempty"`
	Notes                  *string `json:"notes,omitempty"`
	// In-store sales (#1109). Channel is always set; the rest only for
	// in-store orders.
	Channel            string                   `json:"channel"`
	PaymentMethod      *string                  `json:"payment_method,omitempty"`
	PaymentMethodLabel *string                  `json:"payment_method_label,omitempty"`
	SoldByEmail        *string                  `json:"sold_by_email,omitempty"`
	CashTendered       *decimal.Decimal         `json:"cash_tendered,omitempty"`
	Items              []AdminOrderItemResponse `json:"items"`
	Addresses          []AdminAddressResponse   `json:"addresses"`
	PlacedAt           time.Time                `json:"placed_at"`
	CancelledAt        *time.Time               `json:"cancelled_at,omitempty"`
	FulfilledAt        *time.Time               `json:"fulfilled_at,omitempty"`
	CreatedAt          time.Time                `json:"created_at"`
	UpdatedAt          time.Time                `json:"updated_at"`
}

// AdminOrderTaxLineResponse is one row from order_tax_lines in the
// admin wire shape.
type AdminOrderTaxLineResponse struct {
	Description string `json:"description"`
	// Rate is the stored fraction at full precision ("0.0825" = 8.25%).
	Rate         decimal.Decimal `json:"rate"`
	Amount       decimal.Decimal `json:"amount"`
	Jurisdiction string          `json:"jurisdiction,omitempty"`
}

// RefundOrderResponse is the wire shape for a successful refund. It
// anonymously embeds AdminOrderResponse so the response still serializes
// every existing order field inline (callers unmarshalling into a plain
// AdminOrderResponse keep working) while also surfacing the gateway's
// provider_refund_id for reconciliation.
type RefundOrderResponse struct {
	AdminOrderResponse
	ProviderRefundID string `json:"provider_refund_id"`
	AlreadyDone      bool   `json:"already_refunded,omitempty"`
}

// ToAdminOrderResponse renders the persistence types into the wire shape.
// AttachPersonalisation hangs the buyer's answers onto the matching
// lines (#968).
//
// A separate step rather than a parameter on ToAdminOrderResponse: that
// function serves the order LIST as well, and a list must not pay a
// query per order for something only the detail view renders.
func AttachPersonalisation(resp *AdminOrderResponse, rows []order.ItemPersonalisation) {
	if len(rows) == 0 {
		return
	}
	byItem := ToAdminPersonalisations(rows)
	for i := range resp.Items {
		if answers, ok := byItem[resp.Items[i].ID]; ok {
			resp.Items[i].Personalisation = answers
		}
	}
}

func ToAdminOrderResponse(o *order.Order, items []order.OrderItem, addrs []order.OrderAddress) AdminOrderResponse {
	out := AdminOrderResponse{
		ID:                o.ID.String(),
		TenantID:          o.TenantID.String(),
		StoreID:           o.StoreID.String(),
		OrderNumber:       o.OrderNumber,
		IdempotencyKey:    o.IdempotencyKey,
		CustomerEmail:     o.CustomerEmail,
		CustomerName:      o.CustomerName,
		Status:            o.Status,
		PaymentStatus:     o.PaymentStatus,
		FulfillmentStatus: o.FulfillmentStatus,
		Subtotal:          o.Subtotal,
		ShippingTotal:     o.ShippingTotal,
		TaxTotal:          o.TaxTotal,
		TaxInclusive:      o.TaxInclusive,
		DiscountTotal:     o.DiscountTotal,
		GrandTotal:        o.GrandTotal,
		RefundedAmount:    o.RefundedAmount,
		CurrencyCode:      o.CurrencyCode,
		ShippingService:   o.ShippingService,
		ShippingCarrier:   o.ShippingCarrier,

		ShippingOptionName:     o.ShippingOptionName,
		ShippingOptionEstimate: o.ShippingOptionEstimate,
		Notes:                  o.Notes,
		Channel:                o.Channel,
		PaymentMethod:          o.PaymentMethod,
		PaymentMethodLabel:     o.PaymentMethodLabel,
		SoldByEmail:            o.SoldByEmail,
		CashTendered:           o.CashTendered,
		Items:                  make([]AdminOrderItemResponse, 0, len(items)),
		Addresses:              make([]AdminAddressResponse, 0, len(addrs)),
		PlacedAt:               o.PlacedAt,
		CancelledAt:            o.CancelledAt,
		FulfilledAt:            o.FulfilledAt,
		CreatedAt:              o.CreatedAt,
		UpdatedAt:              o.UpdatedAt,
	}
	for _, it := range items {
		var pid, vid *string
		if it.ProductID != nil {
			s := it.ProductID.String()
			pid = &s
		}
		if it.VariantID != nil {
			s := it.VariantID.String()
			vid = &s
		}
		out.Items = append(out.Items, AdminOrderItemResponse{
			ID:            it.ID.String(),
			ProductID:     pid,
			VariantID:     vid,
			TitleSnapshot: it.TitleSnapshot,
			SKUSnapshot:   it.SKUSnapshot,
			OptionSummary: it.OptionSummary,
			UnitPrice:     it.UnitPrice,
			Quantity:      it.Quantity,
			LineTotal:     it.LineTotal,
			CurrencyCode:  it.CurrencyCode,
		})
	}
	for _, a := range addrs {
		out.Addresses = append(out.Addresses, AdminAddressResponse{
			Kind:        a.Kind,
			Name:        a.Name,
			Line1:       a.Line1,
			Line2:       a.Line2,
			City:        a.City,
			Region:      a.Region,
			PostalCode:  a.PostalCode,
			CountryCode: a.CountryCode,
			Phone:       a.Phone,
		})
	}
	return out
}

// -----------------------------------------------------------------------------
// Returns — request bodies
// -----------------------------------------------------------------------------

// ReturnItemRequest is one line of a return.
type ReturnItemRequest struct {
	OrderItemID string  `json:"order_item_id" binding:"required,uuid"`
	Quantity    int     `json:"quantity"      binding:"required,min=1"`
	Reason      *string `json:"reason"`
}

// CreateReturnRequest is the wire body for POST /admin/stores/:storeId/orders/:orderId/returns.
type CreateReturnRequest struct {
	// Type is "return" (refund only, default) or "replace" (exchange).
	Type         string              `json:"type"`
	Reason       *string             `json:"reason"`
	Notes        *string             `json:"notes"`
	Items        []ReturnItemRequest `json:"items"         binding:"required,min=1"`
	CurrencyCode string              `json:"currency_code" binding:"required,len=3"`
}

// ApproveReturnRequest carries the pickup/logistics block the agent
// promises the customer after approval. Optional — POST with an empty
// body simply moves the status to approved without any pickup note.
type ApproveReturnRequest struct {
	PickupDetails string `json:"pickup_details"`
}

// RejectReturnRequest captures the rejection reason.
type RejectReturnRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// MarkRefundedRequest is the wire body for the cross-module refund step.
// PaymentStatus is accepted for backward compatibility but ignored — the
// orderrefund.Coordinator derives partial vs full payment_status itself
// from the amount and the order's running refunded_amount.
type MarkRefundedRequest struct {
	Amount        decimal.Decimal `json:"amount" binding:"required"`
	PaymentStatus string          `json:"payment_status"`
	Reason        string          `json:"reason"`
}

// -----------------------------------------------------------------------------
// Returns — response shape
// -----------------------------------------------------------------------------

// AdminReturnItemResponse is a single line of a return wire response.
type AdminReturnItemResponse struct {
	ID          string `json:"id"`
	OrderItemID string `json:"order_item_id"`
	// Title and SKU of the order line, so the inbox names the product.
	Title string `json:"title,omitempty"`
	SKU   string `json:"sku,omitempty"`
	// UnitPrice is what the buyer paid per unit, to suggest a refund amount.
	UnitPrice *decimal.Decimal `json:"unit_price,omitempty"`
	Quantity  int              `json:"quantity"`
	Reason    *string          `json:"reason,omitempty"`
}

// AdminReturnResponse is the canonical wire shape for a single return.
type AdminReturnResponse struct {
	ID            string           `json:"id"`
	TenantID      string           `json:"tenant_id"`
	StoreID       string           `json:"store_id"`
	OrderID       string           `json:"order_id"`
	ReturnNumber  string           `json:"return_number"`
	Type          string           `json:"type"`
	Status        string           `json:"status"`
	Reason        *string          `json:"reason,omitempty"`
	Notes         *string          `json:"notes,omitempty"`
	PickupDetails *string          `json:"pickup_details,omitempty"`
	RejectReason  *string          `json:"reject_reason,omitempty"`
	RefundAmount  *decimal.Decimal `json:"refund_amount,omitempty"`
	// What the buyer paid for these items: price plus its share of tax and
	// discount, without shipping. The admin pre-fills the refund with it.
	SuggestedRefund *decimal.Decimal          `json:"suggested_refund,omitempty"`
	CurrencyCode    string                    `json:"currency_code"`
	Items           []AdminReturnItemResponse `json:"items"`
	RequestedAt     time.Time                 `json:"requested_at"`
	ApprovedAt      *time.Time                `json:"approved_at,omitempty"`
	RejectedAt      *time.Time                `json:"rejected_at,omitempty"`
	ReceivedAt      *time.Time                `json:"received_at,omitempty"`
	RefundedAt      *time.Time                `json:"refunded_at,omitempty"`
	CreatedAt       time.Time                 `json:"created_at"`
	UpdatedAt       time.Time                 `json:"updated_at"`
}

// ToAdminReturnResponse renders Return + items into the wire shape.
func ToAdminReturnResponse(r *order.Return, items []order.ReturnItem) AdminReturnResponse {
	out := AdminReturnResponse{
		ID:            r.ID.String(),
		TenantID:      r.TenantID.String(),
		StoreID:       r.StoreID.String(),
		OrderID:       r.OrderID.String(),
		ReturnNumber:  r.ReturnNumber,
		Type:          r.Type,
		Status:        r.Status,
		Reason:        r.Reason,
		Notes:         r.Notes,
		PickupDetails: r.PickupDetails,
		RejectReason:  r.RejectReason,
		RefundAmount:  r.RefundAmount,
		CurrencyCode:  r.CurrencyCode,
		Items:         make([]AdminReturnItemResponse, 0, len(items)),
		RequestedAt:   r.RequestedAt,
		ApprovedAt:    r.ApprovedAt,
		RejectedAt:    r.RejectedAt,
		ReceivedAt:    r.ReceivedAt,
		RefundedAt:    r.RefundedAt,
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
	for _, it := range items {
		out.Items = append(out.Items, AdminReturnItemResponse{
			ID:          it.ID.String(),
			OrderItemID: it.OrderItemID.String(),
			Quantity:    it.Quantity,
			Reason:      it.Reason,
		})
	}
	return out
}

// -----------------------------------------------------------------------------
// Abandoned carts — response shape
// -----------------------------------------------------------------------------

// AdminAbandonedCartResponse is the wire shape for an abandoned cart.
type AdminAbandonedCartResponse struct {
	ID               string          `json:"id"`
	TenantID         string          `json:"tenant_id"`
	StoreID          string          `json:"store_id"`
	CartSessionID    string          `json:"cart_session_id"`
	CustomerEmail    *string         `json:"customer_email,omitempty"`
	CustomerName     *string         `json:"customer_name,omitempty"`
	ItemCount        int             `json:"item_count"`
	Subtotal         decimal.Decimal `json:"subtotal"`
	CurrencyCode     string          `json:"currency_code"`
	RecoveryURL      *string         `json:"recovery_url,omitempty"`
	LastActiveAt     time.Time       `json:"last_active_at"`
	RecoverySentAt   *time.Time      `json:"recovery_sent_at,omitempty"`
	ConvertedOrderID *string         `json:"converted_order_id,omitempty"`
}

// ToAdminAbandonedCartResponse renders an AbandonedCart row into the wire shape.
func ToAdminAbandonedCartResponse(c *order.AbandonedCart) AdminAbandonedCartResponse {
	var convertedID *string
	if c.ConvertedOrderID != nil {
		s := c.ConvertedOrderID.String()
		convertedID = &s
	}
	return AdminAbandonedCartResponse{
		ID:               c.ID.String(),
		TenantID:         c.TenantID.String(),
		StoreID:          c.StoreID.String(),
		CartSessionID:    c.CartSessionID,
		CustomerEmail:    c.CustomerEmail,
		CustomerName:     c.CustomerName,
		ItemCount:        c.ItemCount,
		Subtotal:         c.Subtotal,
		CurrencyCode:     c.CurrencyCode,
		RecoveryURL:      c.RecoveryURL,
		LastActiveAt:     c.LastActiveAt,
		RecoverySentAt:   c.RecoverySentAt,
		ConvertedOrderID: convertedID,
	}
}

// attachReturnItemLabels fills each return item's product title and SKU from
// its order line, in one query for every return in the slice.
func attachReturnItemLabels(ctx context.Context, db *gorm.DB, resps []AdminReturnResponse) error {
	var ids []string
	for _, r := range resps {
		for _, it := range r.Items {
			ids = append(ids, it.OrderItemID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var rows []struct {
		ID            string
		TitleSnapshot string
		SKUSnapshot   string
		OptionSummary *string
		UnitPrice     decimal.Decimal
	}
	if err := db.WithContext(ctx).Table("order_items").
		Select("id, title_snapshot, sku_snapshot, option_summary, unit_price").
		Where("id IN ?", ids).Scan(&rows).Error; err != nil {
		return err
	}
	byID := make(map[string]int, len(rows))
	for i, r := range rows {
		byID[r.ID] = i
	}
	for ri := range resps {
		for ii := range resps[ri].Items {
			it := &resps[ri].Items[ii]
			if i, ok := byID[it.OrderItemID]; ok {
				it.Title = rows[i].TitleSnapshot
				if o := rows[i].OptionSummary; o != nil && *o != "" {
					it.Title += " – " + *o
				}
				it.SKU = rows[i].SKUSnapshot
				price := rows[i].UnitPrice
				it.UnitPrice = &price
			}
		}
	}
	return attachRefundSuggestions(ctx, db, resps)
}

// attachRefundSuggestions sets SuggestedRefund on each return from its
// items' prices and the order's totals.
func attachRefundSuggestions(ctx context.Context, db *gorm.DB, resps []AdminReturnResponse) error {
	orderIDs := make([]string, 0, len(resps))
	for _, r := range resps {
		orderIDs = append(orderIDs, r.OrderID)
	}
	var orders []struct {
		ID             string
		Subtotal       decimal.Decimal
		ShippingTotal  decimal.Decimal
		GrandTotal     decimal.Decimal
		RefundedAmount decimal.Decimal
	}
	if err := db.WithContext(ctx).Table("orders").
		Select("id, subtotal, shipping_total, grand_total, refunded_amount").
		Where("id IN ?", orderIDs).Scan(&orders).Error; err != nil {
		return err
	}
	for ri := range resps {
		r := &resps[ri]
		items := decimal.Zero
		for _, it := range r.Items {
			if it.UnitPrice != nil {
				items = items.Add(it.UnitPrice.Mul(decimal.NewFromInt(int64(it.Quantity))))
			}
		}
		for _, o := range orders {
			if o.ID == r.OrderID {
				if s := returnRefundSuggestion(items, o.Subtotal, o.GrandTotal, o.ShippingTotal, o.RefundedAmount); s.IsPositive() {
					r.SuggestedRefund = &s
				}
			}
		}
	}
	return nil
}

// returnRefundSuggestion is the items' share of what the buyer paid for goods
// (grand total less shipping, so tax and discount are included), capped at what
// is still unrefunded.
// shortcut: tax charged on shipping is spread over the goods share; split it out
// if per-line tax is ever stored.
func returnRefundSuggestion(items, subtotal, grand, shipping, refunded decimal.Decimal) decimal.Decimal {
	if !subtotal.IsPositive() || !items.IsPositive() {
		return decimal.Zero
	}
	s := items.Div(subtotal).Mul(grand.Sub(shipping)).Round(2)
	if left := grand.Sub(refunded); s.GreaterThan(left) {
		s = left
	}
	if s.IsNegative() {
		return decimal.Zero
	}
	return s
}
