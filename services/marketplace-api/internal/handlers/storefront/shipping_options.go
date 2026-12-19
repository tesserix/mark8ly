// Package storefront — shipping_options.go: GET /storefront/stores/:storeSlug/shipping-options.
//
// Returns the merchant's configured carriers + service levels and the
// ISO-3166-1 alpha-2 country codes each carrier can deliver to, so the
// checkout UI can render a helpful fallback when a customer's address
// is outside the shipped region. Unlike /shipping-rates this endpoint
// does NOT call any carrier API — it's a pure metadata read.
package storefront

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/delivery"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

// ShippingOptionsHandler serves the public "what does this store ship?"
// summary. Instantiated in main wire-up alongside ShippingRatesHandler.
type ShippingOptionsHandler struct {
	managed  *shipping.ManagedCatalog
	db       *gorm.DB
	logger   *slog.Logger
	delivery *delivery.Service
}

// NewShippingOptionsHandler constructs a ShippingOptionsHandler.
func NewShippingOptionsHandler(db *gorm.DB, logger *slog.Logger) *ShippingOptionsHandler {
	return &ShippingOptionsHandler{db: db, logger: logger}
}

// WithDelivery wires the own-delivery settings so an own-mode store is
// described by its own options, not by carrier configs it no longer uses.
func (h *ShippingOptionsHandler) WithDelivery(svc *delivery.Service) *ShippingOptionsHandler {
	h.delivery = svc
	return h
}

// shippingOptionResponse is one configured-carrier entry.
type shippingOptionResponse struct {
	Carrier            string   `json:"carrier"`
	Mode               string   `json:"mode,omitempty"`
	Services           []string `json:"services"`
	SupportedCountries []string `json:"supported_countries"`
	// Fallback weight for a cart item whose product carries none.
	// Checkout used to hardcode 500g for that case, so an invisible
	// frontend constant set real carrier prices. Migration 000120
	// defaults the column to 500, so exposing it changes no live quote.
	DefaultParcelWeightGrams int `json:"default_parcel_weight_grams"`
}

// serviceLevelsByCarrier mirrors the admin SERVICE_LEVELS catalog.
// Kept in sync by hand because there's no central registry yet.
var serviceLevelsByCarrier = map[string][]string{
	"delhivery":  {"standard", "express"},
	"shiprocket": {"surface", "express"},
	"shipengine": {"standard", "express"},
	"ninjavan":   {"standard", "express"},
}

// carrierSupportedCountries maps each carrier to the countries its SDK
// can quote rates / create labels for. Conservative list; extend as
// coverage is verified.
var carrierSupportedCountries = map[string][]string{
	"delhivery":  {"IN"},
	"shiprocket": {"IN"},
	"shipengine": {"US", "CA", "GB", "AU"},
	"ninjavan":   {"SG", "MY", "TH", "ID", "VN", "PH"},
}

// GetOptions handles GET /storefront/stores/:storeSlug/shipping-options.
func (h *ShippingOptionsHandler) GetOptions(c *gin.Context) {
	storeVal, ok := c.Get("store")
	if !ok {
		respondNotFound(c)
		return
	}
	store, ok := storeVal.(*stores.Store)
	if !ok || store == nil {
		respondNotFound(c)
		return
	}

	ctx := c.Request.Context()
	storeCountry := strings.ToUpper(strings.TrimSpace(store.CountryCode))

	ownOptions := []shippingOptionResponse{}
	// Own delivery: one "own" entry naming the enabled options (the same
	// names /shipping-rates already returns), never a carrier.
	settings, err := deliverySettings(ctx, h.delivery, store)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipping_options: delivery settings lookup failed", "store_id", store.ID, "err", err)
		}
		c.JSON(http.StatusOK, gin.H{"data": []shippingOptionResponse{}})
		return
	}
	if settings.Mode == ownMode {
		names := []string{}
		for _, o := range settings.Options {
			if o.Enabled {
				names = append(names, o.Name)
			}
		}
		out := []shippingOptionResponse{}
		if len(names) > 0 {
			out = append(out, shippingOptionResponse{Carrier: ownCarrier, Services: names, SupportedCountries: []string{storeCountry}})
		}
		if settings.ManualDelivery || !h.managed.Supports(store.CountryCode) {
			c.JSON(http.StatusOK, gin.H{"data": out})
			return
		}
		ownOptions = out
	}

	// Pull every active carrier config for this store. We project the
	// full shipping.CarrierConfig here; only Provider + Mode are
	// surfaced to the client, but reusing the model keeps column names
	// in sync with the migration.
	cfgs, err := loadCarrierConnections(ctx, h.db, h.managed, store.ID)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipping_options: query failed",
				"store_id", store.ID, "err", err)
		}
		c.JSON(http.StatusOK, gin.H{"data": []shippingOptionResponse{}})
		return
	}

	out := ownOptions
	for _, cfg := range cfgs {
		services := serviceLevelsByCarrier[shipping.AdapterProvider(cfg.Provider)]
		if services == nil {
			services = []string{"standard"}
		}
		// Restrict the advertised destinations to the merchant's own
		// store country — v1 only supports intra-country shipping
		// (admin has no per-store ship-to-countries setting yet).
		// Result: storefront's checkout locks the buyer's country to
		// the store's country instead of letting them pick any of the
		// carrier's regional capabilities.
		countries := []string{}
		if cfg.Provider == "easyship" {
			countries = shipping.EasyshipCountries()
			services = []string{"courier rates by address"}
		}
		if cfg.Provider == "mark8ly_mock_shipengine" {
			countries = []string{storeCountry}
		}
		for _, c := range carrierSupportedCountries[shipping.AdapterProvider(cfg.Provider)] {
			if c == storeCountry {
				countries = []string{storeCountry}
				break
			}
		}
		out = append(out, shippingOptionResponse{
			Carrier:                  cfg.Provider,
			Mode:                     cfg.Mode,
			Services:                 services,
			SupportedCountries:       countries,
			DefaultParcelWeightGrams: cfg.DefaultParcelWeightGrams,
		})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *ShippingOptionsHandler) WithManagedShipping(catalog *shipping.ManagedCatalog) *ShippingOptionsHandler {
	h.managed = catalog
	return h
}
