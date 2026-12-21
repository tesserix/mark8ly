// Package admin — settings_meta.go: exposes per-store settings metadata
// derived from the supported_countries table. The admin UI uses this to
// render one configuration card per provider allowed for the store's country,
// rather than dead-ending merchants in an empty state.
package admin

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/country"
)

// SettingsMetaHandler serves read-only settings metadata (supported providers,
// carriers, and tax strategy) for the store's country.
type SettingsMetaHandler struct {
	easyshipMode   string
	manualDelivery bool
	shippitStoreID string
	countryRepo    country.Repository
	logger         *slog.Logger
}

// easyshipStoreCountries are the store countries offered Easyship. It reaches the shipping page
// only where it has been tested (owner, 21 Dec 2026); add a country after its dev test passes.
var easyshipStoreCountries = map[string]bool{"GB": true}

// NewSettingsMetaHandler constructs a SettingsMetaHandler.

func NewSettingsMetaHandler(countryRepo country.Repository, logger *slog.Logger) *SettingsMetaHandler {
	return &SettingsMetaHandler{countryRepo: countryRepo, logger: logger}
}

func (h *SettingsMetaHandler) WithEasyship(enabled bool, mode string) *SettingsMetaHandler {
	if enabled {
		h.easyshipMode = mode
	}
	return h
}

func (h *SettingsMetaHandler) WithShippitManualSetup(enabled bool, storeID string) *SettingsMetaHandler {
	if enabled {
		h.shippitStoreID = storeID
	} else {
		h.shippitStoreID = ""
	}
	return h
}

// supportedProvidersResponse is the wire DTO for the admin supported-providers
// endpoint. PaymentProviders/ShippingCarriers are always non-nil arrays.
type supportedProvidersResponse struct {
	EasyshipLivePilot  bool     `json:"easyship_live_pilot,omitempty"`
	EasyshipMode       string   `json:"easyship_mode,omitempty"`
	ManualDelivery     bool     `json:"manual_delivery"`
	ShippitManualSetup bool     `json:"shippit_manual_setup"`
	CountryCode        string   `json:"country_code"`
	CountryName        string   `json:"country_name"`
	CurrencyCode       string   `json:"currency_code"`
	PaymentProviders   []string `json:"payment_providers"`
	ShippingCarriers   []string `json:"shipping_carriers"`
	TaxStrategy        string   `json:"tax_strategy"`
	TaxRate            *float64 `json:"tax_rate,omitempty"`
}

// GetSupportedProviders handles GET /settings/supported-providers.
//
// Returns the payment providers, shipping carriers, and tax strategy allowed
// for the store's country (read from the supported_countries seed data). The
// admin UI renders one configuration card per entry in payment_providers /
// shipping_carriers, turning the previously empty state into a live picker.
func (h *SettingsMetaHandler) GetSupportedProviders(c *gin.Context) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}

	supported, err := h.countryRepo.GetByCode(c.Request.Context(), store.CountryCode)
	if err != nil {
		// supported_countries is reference data seeded by migration 000008 +
		// re-asserted idempotently by 000090. A missing row is a data-config
		// gap, not a server fault — return 404 so the admin UI degrades to
		// its "unable to load" state instead of a hard 500. We still log so
		// the operator can re-run the seed migration.
		if errors.Is(err, gorm.ErrRecordNotFound) {
			h.logger.Warn("supported country missing — re-run migration 000090 to reseed",
				"country", store.CountryCode)
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
				"error":   "country_not_supported",
				"message": "supported providers not configured for this country",
			})
			return
		}
		h.logger.Error("lookup country for supported providers", "country", store.CountryCode, "err", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to load supported providers",
		})
		return
	}

	resp := supportedProvidersResponse{
		ManualDelivery:     h.manualDelivery,
		ShippitManualSetup: h.shippitStoreID != "" && store.ID == h.shippitStoreID && store.CountryCode == "AU",
		CountryCode:        supported.CountryCode,
		CountryName:        supported.Name,
		CurrencyCode:       supported.CurrencyCode,
		PaymentProviders:   []string(supported.PaymentProviders),
		ShippingCarriers:   []string(supported.ShippingCarriers),
		TaxStrategy:        supported.TaxStrategy,
		TaxRate:            supported.TaxRate,
	}
	if resp.PaymentProviders == nil {
		resp.PaymentProviders = []string{}
	}
	if !h.manualDelivery && h.easyshipMode != "" && easyshipStoreCountries[store.CountryCode] {
		resp.EasyshipMode = h.easyshipMode
		resp.EasyshipLivePilot = h.easyshipMode == "test" && carriersecrets.EasyshipLivePilot(store.TenantID, store.ID)
		if !containsProvider(resp.ShippingCarriers, "easyship") {
			resp.ShippingCarriers = append(resp.ShippingCarriers, "easyship")
		}
	}
	if resp.ShippingCarriers == nil {
		resp.ShippingCarriers = []string{}
	}

	if h.manualDelivery {
		resp.ShippingCarriers = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"data": resp})
}
