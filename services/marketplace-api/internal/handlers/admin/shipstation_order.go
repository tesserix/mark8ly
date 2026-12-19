package admin

import (
	"context"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ExportStationOrder sends one confirmed manual delivery order to the store's
// ShipStation account. Pausing checkout rates does not disable explicit exports.
func (h *ShipmentsHandler) ExportStationOrder(c *gin.Context) {
	h.exportPaidOrder(c, "shipengine", "own", false)
}

func (h *ShipmentsHandler) ExportEasyshipOrder(c *gin.Context) {
	h.exportPaidOrder(c, "easyship", "easyship", false)
}

func (h *ShipmentsHandler) LookupEasyshipOrder(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	h.exportPaidOrder(c, "easyship", "easyship", true)
}

func (h *ShipmentsHandler) exportPaidOrder(c *gin.Context, provider, choice string, lookup bool) {
	if automatedDeliveryDisabled(c, h.manualDelivery) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.Status(404)
		return
	}
	storeID, tenant := c.Param("storeId"), c.GetString("tenant_id")
	var result shipping.StationOrder
	code := 500
	// Serialize lookup and creation across retries from different admin sessions.
	err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o order.Order
		orderQuery := tx
		if !lookup {
			orderQuery = tx.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := orderQuery.Where("id=? AND store_id=? AND tenant_id=? AND deleted_at IS NULL", id, storeID, tenant).First(&o).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				code = 404
			}
			return err
		}
		if o.ShippingCarrier == nil || *o.ShippingCarrier != choice || o.Status == "cancelled" || (o.PaymentStatus != "paid" && !(lookup && o.PaymentStatus == "partially_refunded")) ||
			(!lookup && (o.Status != "confirmed" || o.FulfillmentStatus != "unfulfilled")) {
			code = 409
			return errors.New("order not eligible")
		}
		var count int64
		if err := tx.Model(&shipping.ShipmentRecord{}).Where("order_id=?", id).Count(&count).Error; err != nil {
			return err
		}
		if !lookup && count != 0 {
			code = 409
			return errors.New("shipment exists")
		}
		var cfg shipping.CarrierConfig
		query := tx.Where("store_id=? AND tenant_id=? AND provider=?", storeID, tenant, provider)
		if provider == "shipengine" {
			query = query.Where("mode='live'")
		}
		if err := query.First(&cfg).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				code = 422
			}
			return err
		}
		if provider == "easyship" && !cfg.Enabled {
			code = 409
			return errors.New("Easyship is paused")
		}
		matches := carriersecrets.StationReferenceMatches(cfg.APIKey, tenant, storeID)
		if provider == "easyship" {
			matches = carriersecrets.EasyshipReferenceMatches(cfg.APIKey, tenant, storeID) && o.ShippingService != nil
		}
		if cfg.WarehouseID == nil || !matches {
			code = 422
			return errors.New("missing connection")
		}
		key, secret, err := h.resolveCarrierCreds(ctx, &cfg)
		if err != nil {
			return err
		}
		carrier, err := shipping.NewCarrier(cfg.Provider, key, secret, cfg.Mode)
		if err != nil {
			return err
		}
		if lookup {
			easy, ok := carrier.(*shipping.Easyship)
			if !ok || o.ShippingService == nil {
				code = 422
				return errors.New("missing Easyship service")
			}
			result, err = easy.LookupOrder(ctx, id.String(), *o.ShippingService)
			if err != nil {
				code = 502
			}
			return err
		}
		if _, err := h.warehouseRepo.LiveForStore(ctx, tx, cfg.WarehouseID.String(), storeID); err != nil {
			code = 422
			return err
		}
		var addr order.OrderAddress
		var items []order.OrderItem
		if err := tx.Where("order_id=? AND kind='shipping'", id).First(&addr).Error; err != nil {
			return err
		}
		if err := tx.Where("order_id=?", id).Order("id").Find(&items).Error; err != nil {
			return err
		}
		scoped := *h
		scoped.db = tx
		pickup := scoped.resolvePickupAddress(ctx, &cfg)
		if provider == "easyship" && (pickup.Email == "" || pickup.Phone == "") {
			code = 422
			return errors.New("missing pickup contact")
		}
		if pickup.Line1 == "" || pickup.CountryCode == "" || len(items) == 0 {
			code = 422
			return errors.New("missing order details")
		}
		from, to, parcels := scoped.shipmentDetails(ctx, pickup, o, addr, items)
		if provider == "easyship" {
			lines := make([]shipping.EasyshipLine, len(items))
			for i, it := range items {
				if it.VariantID == nil {
					code = 422
					return errors.New("missing Easyship variant")
				}
				lines[i] = shipping.EasyshipLine{VariantID: it.VariantID.String(), Quantity: it.Quantity}
			}
			var catalogErr error
			parcels, catalogErr = shipping.EasyshipParcels(ctx, tx, storeID, o.CurrencyCode, cfg.Mode, cfg.DefaultParcelWeightGrams, lines)
			if catalogErr != nil {
				code = 422
				return catalogErr
			}
		}
		prices := make([]decimal.Decimal, len(items))
		for i, item := range items {
			prices[i] = item.UnitPrice
		}
		exporter, ok := carrier.(interface {
			ExportOrder(context.Context, shipping.PaidOrder) (shipping.StationOrder, error)
		})
		if !ok {
			return errors.New("invalid carrier")
		}
		input := shipping.PaidOrder{ShipmentRequest: shipping.ShipmentRequest{OrderID: id.String(), FromAddress: from, ToAddress: to, Items: parcels, CurrencyCode: o.CurrencyCode}, Number: o.OrderNumber, AmountPaid: o.GrandTotal,
			ShippingPaid: o.ShippingTotal, TaxPaid: o.TaxTotal, UnitPrices: prices,
		}
		if provider == "easyship" {
			input.Service = *o.ShippingService
		}
		result, err = exporter.ExportOrder(ctx, input)
		if err != nil {
			code = 502
		}
		return err
	})
	if err != nil {
		if errors.Is(err, shipping.ErrStationPlan) {
			c.JSON(422, gin.H{"error": "shipstation_plan_restricted"})
			return
		}
		c.JSON(code, gin.H{"error": "Shipping export could not be confirmed."})
		return
	}
	c.JSON(200, gin.H{"data": result})
}
