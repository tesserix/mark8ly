package admin

import (
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/shippingconnect"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

func (h *ShippingSettingsHandler) prepareEasyship(c *gin.Context, store *stores.Store, req shippingUpsertRequest, existing ShippingCarrierConfigRow) (string, bool) {
	c.Header("Cache-Control", "no-store")
	fail := func(code int, msg string) (string, bool) {
		c.JSON(code, gin.H{"error": "easyship_setup", "message": msg})
		return "", false
	}
	if h.stationConnector == nil || h.stationTarget.Account() == "" {
		return fail(503, "Easyship setup is unavailable.")
	}
	if !h.stationTarget.AllowsEasyship(store.TenantID, store.ID, req.Mode) || req.SecretKey != "" || req.PublishWarehouse {
		return fail(400, "Use the Easyship access token for this environment.")
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 22*time.Second)
	defer cancel()
	wh, err := h.warehouseRepo.LiveForStore(ctx, h.db, req.WarehouseID, store.ID)
	if err != nil || wh.TenantID != store.TenantID || wh.CountryCode != store.CountryCode {
		return fail(400, "Choose a current warehouse in the store country.")
	}
	if wh.Email == "" || wh.Phone == "" {
		return fail(400, "Add the pickup phone and email to this warehouse before connecting Easyship.")
	}
	key, ref := strings.TrimSpace(req.APIKey), existing.APIKeyEncrypted
	if key == "" {
		if !carriersecrets.EasyshipReferenceMatches(ref, store.TenantID, store.ID) || existing.Mode != req.Mode {
			return fail(400, "Enter an Easyship token.")
		}
		if !req.IsActive {
			return ref, true
		}
		key, err = h.resolveCred(carriersecrets.ForShippingAccount(ctx, "easyship", store.TenantID, store.ID), ref)
		if err != nil {
			return fail(503, "Could not read your saved connection.")
		}
	}
	carrier, err := shipping.NewEasyship(key, req.Mode, h.easyshipTransport)
	if err != nil || !shippingconnect.ValidKey(key) {
		return fail(400, "Check that the token matches the selected Easyship environment.")
	}
	origin := shipping.Address{Line1: wh.Line1, Line2: wh.Line2, Region: wh.Region, City: wh.City, PostalCode: wh.PostalCode, CountryCode: wh.CountryCode}
	// An empty list is valid for export-only couriers. This verifies access,
	// without promising any particular domestic or international service.
	_, err = carrier.GetRates(ctx, shipping.RateRequest{FromAddress: origin, ToAddress: origin, CurrencyCode: store.CurrencyCode, Items: []shipping.ParcelItem{{Title: "Sample vase", EasyshipCategory: "home_decor", DeclaredUnitPrice: "10", WeightGrams: 500, Quantity: 1, LengthCM: 10, WidthCM: 10, HeightCM: 10}}})
	if err != nil {
		return fail(422, "Could not verify Easyship. Check the warehouse address, token, plan and advanced rate permission.")
	}
	if strings.TrimSpace(req.APIKey) == "" {
		return ref, true
	}
	generation := uuid.NewString()
	name, err := h.stationTarget.EasyshipParameter(store.TenantID, store.ID, generation)
	if err != nil {
		return fail(400, "Invalid store identity.")
	}
	result := h.stationConnector.Connect(ctx, shippingconnect.Input{Easyship: true, TenantID: store.TenantID, StoreID: store.ID, GrantID: generation, APIKey: key})
	if result.Status != "ready" || result.Error != "" {
		return fail(503, "Could not confirm secure storage. Your existing connection is unchanged.")
	}
	return "ssm://" + name, true
}
