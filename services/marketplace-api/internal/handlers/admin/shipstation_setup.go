package admin

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/shippingconnect"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

type stationAccount interface {
	Setup(context.Context, string, shipping.Address, shipping.SetupOptions) (shipping.ShipStationSetup, error)
}

func checkStation(ctx context.Context, account stationAccount, req shippingUpsertRequest, name string, origin shipping.Address) (shipping.ShipStationSetup, error) {
	info, err := account.Setup(ctx, name, origin, shipping.SetupOptions{PublishWarehouse: req.PublishWarehouse && !req.CheckStation, RequireCarrier: req.IsActive})
	switch {
	case errors.Is(err, shipping.ErrStationPlan):
		return info, errors.New("Your ShipStation plan does not include this API operation. Check your API features in ShipStation or save a paused connection without publishing the warehouse.")
	case errors.Is(err, shipping.ErrCarrierAuthentication):
		return info, errors.New("ShipStation rejected the key. Check V2 access and key expiry.")
	case errors.Is(err, shipping.ErrShipStationWarehouseConflict):
		return info, errors.New("A ShipStation warehouse has this name and a different address. Review it before publishing.")
	case err != nil:
		return info, errors.New("Could not confirm ShipStation setup. Check your account and warehouse before retrying.")
	case !req.CheckStation && req.IsActive && info.Carriers == 0:
		return info, errors.New("No carrier can quote rates. Activate a carrier in ShipStation or untick Active to save a paused connection.")
	}
	return info, nil
}

func (h *ShippingSettingsHandler) WithStationConnector(s shippingconnect.Connector, target carriersecrets.CredentialTarget) *ShippingSettingsHandler {
	h.stationTarget = target
	h.stationConnector = s
	return h
}

// prepareStation only accepts a warehouse owned by the store in the owner-authorized route.
func (h *ShippingSettingsHandler) prepareStation(c *gin.Context, store *stores.Store, req shippingUpsertRequest, existing ShippingCarrierConfigRow) (string, *shipping.ShipStationSetup, bool) {
	c.Header("Cache-Control", "no-store")
	fail := func(status int, msg string) (string, *shipping.ShipStationSetup, bool) {
		c.JSON(status, gin.H{"error": "shipstation_setup", "message": msg})
		return "", nil, false
	}
	if req.SecretKey != "" {
		return fail(400, "ShipStation V2 uses one API key. Leave the secret field blank.")
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 22*time.Second)
	defer cancel()
	wh, err := h.warehouseRepo.LiveForStore(ctx, h.db, req.WarehouseID, store.ID)
	if err != nil || wh.TenantID != store.TenantID || wh.CountryCode != store.CountryCode {
		return fail(400, "Select a current warehouse in your store country.")
	}
	ref := existing.APIKeyEncrypted
	key := strings.TrimSpace(req.APIKey)
	if key == "" && !req.CheckStation && !req.PublishWarehouse && !req.IsActive && existing.Mode == req.Mode {
		return ref, nil, true
	}
	if key == "" {
		key, err = h.resolveCred(carriersecrets.ForShippingAccount(ctx, "shipengine", store.TenantID, store.ID), ref)
		if err != nil {
			return fail(503, "The saved ShipStation key could not be read.")
		}
	} else if !req.CheckStation && h.stationConnector == nil {
		return fail(503, "Secure ShipStation setup is unavailable. Your saved settings have not changed.")
	}
	if h.stationTarget == carriersecrets.Production && req.Mode != "live" {
		return fail(400, "Use a live ShipStation account in production.")
	}
	if !shippingconnect.ValidKey(key) {
		return fail(400, "Enter a valid ShipStation API V2 key.")
	}
	carrier, err := shipping.NewCarrier("shipengine", key, "", req.Mode)
	if err != nil {
		if req.Mode == "test" {
			return fail(400, "This is a Live key: test keys start with TEST_. Switch Mode to Live, or paste a TEST_ key.")
		}
		return fail(400, "This is a test key (it starts with TEST_). Switch Mode to Test, or paste your Live key.")
	}
	name := wh.ContactPerson
	if name == "" {
		name = wh.Name
	}
	address := shipping.Address{Name: name, Phone: wh.Phone, Email: wh.Email, Line1: wh.Line1, Line2: wh.Line2, City: wh.City, Region: wh.Region, PostalCode: wh.PostalCode, CountryCode: wh.CountryCode}
	account := h.stationSetup
	if account == nil {
		account = carrier.(*shipping.ShipStationV2Carrier)
	}
	info, err := checkStation(ctx, account, req, wh.Name, address)
	if err != nil {
		return fail(http.StatusUnprocessableEntity, err.Error())
	}
	if req.CheckStation {
		c.JSON(200, gin.H{"data": gin.H{"shipstation": info}})
		return "", nil, false
	}
	if strings.TrimSpace(req.APIKey) != "" {
		generation := uuid.NewString()
		parameter, err := h.stationTarget.StationParameter(store.TenantID, store.ID, generation)
		if err != nil {
			return fail(400, "Invalid store identity.")
		}
		result := h.stationConnector.Connect(ctx, shippingconnect.Input{TenantID: store.TenantID, StoreID: store.ID, GrantID: generation, APIKey: key})
		if result.Error != "" || result.Status != "ready" {
			return fail(503, "Credential storage could not be confirmed. Check your ShipStation warehouse before retrying.")
		}
		ref = "ssm://" + parameter
	}
	return ref, &info, true
}
