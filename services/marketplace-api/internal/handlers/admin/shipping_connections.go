package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"net/http"
)

// ShippingConnections lists usable connection identities for fulfilment staff.
// It deliberately omits credentials and does not require settings permissions.
func (h *ShipmentsHandler) ShippingConnections(c *gin.Context) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	cfgs, err := h.repo.ListCarrierConfigs(c.Request.Context(), store.ID)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "shipping_unavailable", "message": "Could not load shipping connections."})
		return
	}
	out := []gin.H{}
	for _, cfg := range cfgs {
		if !cfg.Enabled || cfg.APIKey == "" || cfg.WarehouseID == nil {
			continue
		}
		key := "metadata-only"
		if cfg.Mode == "test" {
			key = "TEST_metadata-only"
		}
		if shipping.IsSimulatedProvider(cfg.Provider) {
			key = "TEST_simulation:happy"
		}
		adapter, adapterErr := shipping.NewCarrier(cfg.Provider, key, "metadata-only", cfg.Mode, store.CountryCode)
		if adapterErr != nil {
			continue
		}
		eligible := false
		for _, country := range adapter.SupportedCountries() {
			if country == store.CountryCode {
				eligible = true
				break
			}
		}
		if !eligible {
			continue
		}
		name := map[string]string{"shippit": "Shippit", "shipengine": "ShipStation", "delhivery": "Delhivery", "ninjavan": "Ninja Van"}[shipping.AdapterProvider(cfg.Provider)]
		ownership := "merchant"
		if shipping.IsManagedProvider(cfg.Provider) {
			name = "Mark8ly shipping"
			ownership = "platform"
			if cfg.Provider == "mark8ly_mock_shiprocket" {
				name = "Shiprocket · Simulation"
			}
		}
		out = append(out, gin.H{"provider": cfg.Provider, "name": name, "ownership": ownership, "mode": cfg.Mode, "simulation": shipping.IsSimulatedProvider(cfg.Provider)})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}
