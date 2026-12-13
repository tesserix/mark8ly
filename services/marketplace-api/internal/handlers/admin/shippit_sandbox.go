package admin

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"gorm.io/gorm"
)

func (h *ShippingSettingsHandler) WithShippitSandbox(catalog *shipping.ShippitSandboxCatalog) *ShippingSettingsHandler {
	h.shippitSandbox = catalog
	return h
}

type ShippitSandboxAddress struct {
	Line1       string `json:"line1" binding:"required"`
	Line2       string `json:"line2"`
	City        string `json:"city" binding:"required"`
	Region      string `json:"region" binding:"required"`
	PostalCode  string `json:"postal_code" binding:"required,len=4"`
	CountryCode string `json:"country_code" binding:"required,eq=AU"`
}
type ShippitSandboxParcel struct {
	Quantity    int     `json:"quantity" binding:"required,min=1,max=1000"`
	WeightGrams int     `json:"weight_grams" binding:"required,min=1,max=1000000"`
	LengthCM    float64 `json:"length_cm" binding:"min=0"`
	WidthCM     float64 `json:"width_cm" binding:"min=0"`
	HeightCM    float64 `json:"height_cm" binding:"min=0"`
}
type shippitSandboxRequest struct {
	WarehouseID string                 `json:"warehouse_id" binding:"required,uuid"`
	ShipTo      ShippitSandboxAddress  `json:"ship_to" binding:"required"`
	Items       []ShippitSandboxParcel `json:"items" binding:"required,min=1,max=1000,dive"`
}

// VerifyShippitSandbox checks an operator-provisioned key without storing or purchasing anything.
func (h *ShippingSettingsHandler) VerifyShippitSandbox(c *gin.Context) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64*1024)
	var req shippitSandboxRequest
	if c.ShouldBindJSON(&req) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "validation_failed", "message": "Provide a valid warehouse and quote request."})
		return
	}
	warehouseID, err := uuid.Parse(req.WarehouseID)
	if err != nil || warehouseID.String() != req.WarehouseID || warehouseID == uuid.Nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "validation_failed", "message": "Provide a valid warehouse."})
		return
	}
	ref := h.shippitSandbox.Reference(store.TenantID, store.ID, req.WarehouseID)
	if store.CountryCode != "AU" || ref == "" || h.secretStore == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "shippit_sandbox_not_configured", "message": "Shippit staging is not configured for this pickup location."})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	var wh warehouse.Warehouse
	lookupErr := h.db.WithContext(ctx).Where("id = ? AND store_id = ? AND tenant_id = ? AND archived_at IS NULL", req.WarehouseID, store.ID, store.TenantID).Take(&wh).Error
	if errors.Is(lookupErr, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found", "message": "Warehouse not found."})
		return
	}
	if lookupErr != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "shipping_unavailable", "message": "Could not load the pickup location. Try again."})
		return
	}
	key, err := h.secretStore.Get(ctx, ref)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "credential_store_unavailable", "message": "The staging credential is unavailable."})
		return
	}
	carrier, err := shipping.NewShippitCarrier(key, "test", h.shippitTransport)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "credential_store_unavailable", "message": "The staging credential is invalid."})
		return
	}
	items := make([]shipping.ParcelItem, 0, len(req.Items))
	for _, item := range req.Items {
		items = append(items, shipping.ParcelItem{Quantity: item.Quantity, WeightGrams: item.WeightGrams, LengthCM: item.LengthCM, WidthCM: item.WidthCM, HeightCM: item.HeightCM})
	}
	rates, err := carrier.GetRates(ctx, shipping.RateRequest{
		FromAddress: shipping.Address{Line1: wh.Line1, Line2: wh.Line2, City: wh.City, Region: wh.Region, PostalCode: wh.PostalCode, CountryCode: wh.CountryCode},
		ToAddress:   shipping.Address{Line1: req.ShipTo.Line1, Line2: req.ShipTo.Line2, City: req.ShipTo.City, Region: req.ShipTo.Region, PostalCode: req.ShipTo.PostalCode, CountryCode: req.ShipTo.CountryCode},
		Items:       items, CurrencyCode: "AUD",
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "shippit_verification_failed", "message": "Could not verify the pickup location and obtain staging rates. Check the Shippit account, address and carrier setup."})
		return
	}
	quotes := make([]gin.H, 0, len(rates))
	for _, rate := range rates {
		quotes = append(quotes, gin.H{"carrier": rate.Carrier, "carrier_id": rate.CarrierID, "service": rate.Service, "price": rate.Price.StringFixed(2), "currency_code": rate.CurrencyCode})
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"mode": "test", "account_verified": true, "scope": "staging_quotes_only", "booking_enabled": false, "quotes": quotes}})
}
