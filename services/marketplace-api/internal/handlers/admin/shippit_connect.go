package admin

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/shippingconnect"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
)

func (h *ShippingSettingsHandler) WithShippitConnector(connector shippingconnect.Connector, storeID string) *ShippingSettingsHandler {
	h.shippitConnector = connector
	h.shippitStoreID = storeID
	return h
}

type shippitConnectRequest struct {
	APIKey      string `json:"api_key"`
	WarehouseID string `json:"warehouse_id"`
}

// ConnectShippit never sends credential values to the legacy settings secret store.
func (h *ShippingSettingsHandler) ConnectShippit(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	if store.CountryCode != "AU" || h.shippitConnector == nil || h.shippitStoreID == "" || store.ID != h.shippitStoreID {
		c.JSON(503, gin.H{"error": "shippit_setup_unavailable", "message": "Shippit setup is not available yet. Your existing delivery options remain available."})
		return
	}
	var req shippitConnectRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	if c.ShouldBindJSON(&req) != nil || !shippingconnect.ValidKey(req.APIKey) {
		c.JSON(400, gin.H{"error": "validation_failed", "message": "Enter a valid Shippit API key and pickup warehouse."})
		return
	}
	whID, err := uuid.Parse(req.WarehouseID)
	actor, actorErr := uuid.Parse(c.GetString("user_id"))
	if err != nil || whID == uuid.Nil || whID.String() != req.WarehouseID || actorErr != nil || actor == uuid.Nil {
		c.JSON(400, gin.H{"error": "validation_failed", "message": "Select a valid pickup warehouse and sign in again if your session expired."})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 26*time.Second)
	defer cancel()
	var wh warehouse.Warehouse
	lookup := h.db.WithContext(ctx).Where("id=? AND store_id=? AND tenant_id=? AND archived_at IS NULL", req.WarehouseID, store.ID, store.TenantID).Take(&wh)
	if lookup.Error != nil {
		if !errors.Is(lookup.Error, gorm.ErrRecordNotFound) {
			c.JSON(503, gin.H{"error": "shipping_unavailable", "message": "Could not verify the warehouse. Try again later."})
			return
		}
		c.JSON(400, gin.H{"error": "warehouse_unavailable", "message": "Choose an available pickup warehouse."})
		return
	}
	grant := shippingconnect.Grant{ID: uuid.NewString(), TenantID: store.TenantID, StoreID: store.ID, WarehouseID: wh.ID, ActorID: actor.String(), Mode: "test", Status: "pending", ExpiresAt: time.Now().Add(2 * time.Minute)}
	if err = h.db.WithContext(ctx).Create(&grant).Error; err != nil {
		c.JSON(503, gin.H{"error": "shippit_setup_unavailable", "message": "Could not start setup. Try again later."})
		return
	}
	out := h.shippitConnector.Connect(ctx, shippingconnect.Input{GrantID: grant.ID, APIKey: req.APIKey})
	req.APIKey = ""
	if out.Error != "" {
		message := "Could not complete setup. Check your Shippit staging key and ensure its pickup address matches the selected warehouse."
		if out.Error == "credential_unavailable" {
			c.JSON(http.StatusConflict, gin.H{"error": "shippit_credential_unavailable", "message": "Use a dedicated Shippit account for this store and pickup location. Contact support if setup remains unavailable."})
			return
		}
		switch out.Error {
		case "already_connected":
			message = "This store already has a Shippit connection. Review it before connecting another account."
		case "key_rejected":
			message = "Shippit didn't accept this key. Use a key from app.staging.shippit.com (not app.shippit.com) with the permissions listed in the setup steps."
		case "address_mismatch":
			message = "Shippit's pickup address doesn't match this warehouse"
			if len(out.Fields) > 0 {
				message += " (" + strings.Join(out.Fields, ", ") + " differ)"
			}
			message += ". Make them identical in Shippit staging or in Ships from, then try again."
		case "provider_unavailable":
			message = "Shippit staging didn't respond properly. Try again in a few minutes."
		}
		if out.Error == "reconciliation_required" || out.Error == "provisioner_unavailable" || out.Error == "grant_unavailable" {
			message = "Setup may still be processing. Refresh delivery settings before submitting another key; contact support if it remains incomplete."
		}
		c.JSON(502, gin.H{"error": "shippit_connection_failed", "code": out.Error, "message": message, "operation_id": grant.ID})
		return
	}
	c.JSON(200, gin.H{"data": gin.H{"provider": "shippit", "mode": "test", "state": out.Status, "booking_enabled": out.Status == "ready"}})
}
