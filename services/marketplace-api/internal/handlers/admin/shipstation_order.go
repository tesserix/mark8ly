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
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND store_id=? AND tenant_id=? AND deleted_at IS NULL", id, storeID, tenant).First(&o).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				code = 404
			}
			return err
		}
		if o.ShippingCarrier == nil || *o.ShippingCarrier != "own" || o.PaymentStatus != "paid" || o.Status != "confirmed" || o.FulfillmentStatus != "unfulfilled" {
			code = 409
			return errors.New("order not eligible")
		}
		var count int64
		if err := tx.Model(&shipping.ShipmentRecord{}).Where("order_id=?", id).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			code = 409
			return errors.New("shipment exists")
		}
		var cfg shipping.CarrierConfig
		if err := tx.Where("store_id=? AND tenant_id=? AND provider='shipengine' AND mode='live'", storeID, tenant).First(&cfg).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				code = 422
			}
			return err
		}
		if cfg.WarehouseID == nil || !carriersecrets.StationReferenceMatches(cfg.APIKey, tenant, storeID) {
			code = 422
			return errors.New("missing connection")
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
		if pickup.Line1 == "" || pickup.CountryCode == "" || len(items) == 0 {
			code = 422
			return errors.New("missing order details")
		}
		from, to, parcels := scoped.shipmentDetails(ctx, pickup, o, addr, items)
		prices := make([]decimal.Decimal, len(items))
		for i, item := range items {
			prices[i] = item.UnitPrice
		}
		key, secret, err := h.resolveCarrierCreds(ctx, &cfg)
		if err != nil {
			return err
		}
		carrier, err := shipping.NewCarrier(cfg.Provider, key, secret, cfg.Mode)
		if err != nil {
			return err
		}
		station, ok := carrier.(*shipping.ShipStationV2Carrier)
		if !ok {
			return errors.New("invalid carrier")
		}
		result, err = station.ExportOrder(ctx, shipping.PaidOrder{ShipmentRequest: shipping.ShipmentRequest{OrderID: id.String(), FromAddress: from, ToAddress: to, Items: parcels, CurrencyCode: o.CurrencyCode}, Number: o.OrderNumber, AmountPaid: o.GrandTotal,
			ShippingPaid: o.ShippingTotal, TaxPaid: o.TaxTotal, UnitPrices: prices,
		})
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
		c.JSON(code, gin.H{"error": "ShipStation export could not be confirmed."})
		return
	}
	c.JSON(200, gin.H{"data": result})
}
