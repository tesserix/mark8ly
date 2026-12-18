package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"gorm.io/gorm"
)

func (h *ShippingSettingsHandler) stagingCarrier(ctx context.Context, cfg shipping.CarrierConfig) (*shipping.ShippitCarrier, error) {
	if h.secretStore == nil || h.shippitStoreID == "" || cfg.StoreID.String() != h.shippitStoreID || !cfg.Enabled || cfg.Provider != "shippit" || cfg.Mode != "test" || cfg.WarehouseID == nil {
		return nil, errors.New("shippit unavailable")
	}
	if err := carriersecrets.ValidateTenantShippingReference(cfg.APIKey, cfg.TenantID.String(), cfg.StoreID.String(), cfg.WarehouseID.String()); err != nil {
		return nil, err
	}
	key, err := h.secretStore.Get(carriersecrets.ForShippingAccount(ctx, cfg.Provider, cfg.TenantID.String(), cfg.StoreID.String()), cfg.APIKey)
	if err != nil {
		return nil, err
	}
	return shipping.NewShippitCarrier(key, cfg.Mode, h.shippitTransport)
}

// EnableShippitWebhook serializes owner requests for the same connection. The
// provider list is checked again after a timeout before creating anything.
func (h *ShippingSettingsHandler) EnableShippitWebhook(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	if store.CountryCode != "AU" || h.shippitStoreID == "" || store.ID != h.shippitStoreID || h.shippitConnector == nil {
		c.Status(404)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked bool
		if err := tx.Raw("SELECT pg_try_advisory_xact_lock(hashtextextended(?,0))", "shippit-webhook:"+store.ID).Scan(&locked).Error; err != nil || !locked {
			return errors.New("setup busy")
		}
		var cfg shipping.CarrierConfig
		if err := tx.Where("tenant_id=? AND store_id=? AND provider='shippit' AND mode='test' AND is_active", store.TenantID, store.ID).Take(&cfg).Error; err != nil {
			return err
		}
		carrier, err := h.stagingCarrier(ctx, cfg)
		if err != nil {
			return err
		}
		return carrier.EnsureWebhook(ctx, cfg)
	})
	if err != nil {
		c.JSON(502, gin.H{"error": "webhook_unconfirmed"})
		return
	}
	c.JSON(200, gin.H{"data": gin.H{"configured": true}})
}

func shippitWebhookShipment(db *gorm.DB, cfg shipping.CarrierConfig, ref uuid.UUID, tracking string) (shipping.ShipmentRecord, error) {
	var rec shipping.ShipmentRecord
	err := db.Table("shipments AS s").
		Select("s.id,s.tenant_id,s.store_id,s.order_id,s.status,s.carrier,s.tracking_number,s.currency_code").
		Joins("JOIN shippit_commands AS cmd ON cmd.tenant_id=s.tenant_id AND cmd.store_id=s.store_id AND cmd.order_id=s.order_id AND cmd.tracking_number=s.tracking_number").
		Where("cmd.id=? AND cmd.config_id=? AND cmd.state='booked'", ref, cfg.ID).
		Where("s.tenant_id=? AND s.store_id=? AND s.carrier='shippit' AND s.tracking_number=?", cfg.TenantID, cfg.StoreID, tracking).
		Take(&rec).Error
	return rec, err
}

// ShippitWebhook treats the event as a hint. No addresses, state or tenant
// identifiers from the body are trusted, persisted or echoed.
func (h *ShippingSettingsHandler) ShippitWebhook(shipments *ShipmentsHandler) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		id, err := uuid.Parse(c.Param("connection"))
		token := c.GetHeader(shipping.ShippitHookHeader)
		if err != nil || len(token) != 43 || h.shippitStoreID == "" || len(c.Request.Header.Values(shipping.ShippitHookHeader)) != 1 {
			c.Status(401)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 22*time.Second)
		defer cancel()
		db := h.db.WithContext(ctx)
		var cfg shipping.CarrierConfig
		if err = db.Where("id=? AND store_id=? AND provider='shippit' AND mode='test' AND is_active", id, h.shippitStoreID).Take(&cfg).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.Status(401)
			} else {
				c.Status(503)
			}
			return
		}
		carrier, err := h.stagingCarrier(ctx, cfg)
		if err != nil {
			c.Status(503)
			return
		}
		if !carrier.ValidWebhook(cfg, token) {
			c.Status(401)
			return
		}
		var event struct {
			Tracking  string `json:"tracking_number"`
			Reference string `json:"retailer_reference"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10))
		if decoder.Decode(&event) != nil || decoder.Decode(&struct{}{}) != io.EOF {
			c.Status(400)
			return
		}
		ref, err := uuid.Parse(event.Reference)
		if err != nil || event.Tracking == "" || len(event.Tracking) > 100 {
			c.Status(200)
			return
		}
		rec, err := shippitWebhookShipment(db, cfg, ref, event.Tracking)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.Status(200)
			return
		}
		if err != nil {
			c.Status(503)
			return
		}
		if rec.Status == "delivered" || rec.Status == "cancelled" {
			c.Status(200)
			return
		}
		tracking, err := carrier.GetTracking(ctx, rec.TrackingNumber)
		if err != nil {
			c.Status(503)
			return
		}
		if _, err = shipments.AdvanceShipmentFromTracking(ctx, &rec, tracking); err != nil {
			c.Status(503)
			return
		}
		c.Status(200)
	}
}
