package storefront

import (
	"context"
	"time"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

func (h *OrderDetailHandler) WithEasyshipStatus(secrets carriersecrets.Store, manualOnly bool) *OrderDetailHandler {
	if !manualOnly {
		h.shippingSecrets = secrets
	}
	return h
}

// Called only after the order page's store and customer checks. Keep IDs,
// tracking numbers, internal references and raw provider fields off this DTO.
func (h *OrderDetailHandler) easyshipUpdate(ctx context.Context, store *stores.Store, o *order.Order) string {
	if h.shippingSecrets == nil || o.ShippingCarrier == nil || *o.ShippingCarrier != "easyship" || o.ShippingService == nil ||
		o.StoreID.String() != store.ID || o.TenantID.String() != store.TenantID || o.Status == "cancelled" ||
		(o.PaymentStatus != "paid" && o.PaymentStatus != "partially_refunded") {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cfg, err := shipping.NewRepository(h.db).GetCarrierConfig(ctx, store.ID, "easyship")
	if err != nil || cfg.TenantID != o.TenantID || cfg.WarehouseID == nil || !carriersecrets.EasyshipReferenceMatches(cfg.APIKey, store.TenantID, store.ID) {
		return ""
	}
	key, err := h.shippingSecrets.Get(carriersecrets.ForShippingAccount(ctx, "easyship", store.TenantID, store.ID), cfg.APIKey)
	if err != nil {
		return ""
	}
	client, err := shipping.NewEasyship(key, cfg.Mode, nil)
	if err != nil {
		return ""
	}
	result, err := client.LookupOrder(ctx, o.ID.String(), *o.ShippingService)
	if err != nil {
		return "Shipment update unavailable"
	}
	return result.DeliveryUpdate
}
