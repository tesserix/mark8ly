package storefront

import (
	"context"
	"slices"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/delivery"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"gorm.io/gorm"
)

// loadCarrierConnections shares the account catalog with labels and tracking.
func loadCarrierConnections(ctx context.Context, db *gorm.DB, catalog *shipping.ManagedCatalog, storeID string) ([]carrierConfigRow, error) {
	configs, err := shipping.WithManagedAccounts(shipping.NewRepository(db), db, catalog).ListCarrierConfigs(ctx, storeID)
	if err != nil {
		return nil, err
	}
	out := make([]carrierConfigRow, 0, len(configs))
	hasStation := slices.ContainsFunc(configs, realStation)
	for _, cfg := range configs {
		if cfg.Provider == "easyship" && (cfg.WarehouseID == nil || !carriersecrets.EasyshipReferenceMatches(cfg.APIKey, cfg.TenantID.String(), storeID)) {
			continue
		}
		if !cfg.Enabled || (hasStation && shipping.IsSimulatedProvider(cfg.Provider)) {
			continue
		}
		row := carrierConfigRow{ID: cfg.ID.String(), TenantID: cfg.TenantID.String(), Provider: cfg.Provider, APIKey: cfg.APIKey, SecretKey: cfg.SecretKey,
			Mode: cfg.Mode, HandlingFee: cfg.HandlingFee, FreeShippingMin: &cfg.FreeShippingThreshold, IsActive: cfg.Enabled, DefaultParcelWeightGrams: cfg.DefaultParcelWeightGrams}
		if cfg.WarehouseID != nil {
			id := cfg.WarehouseID.String()
			row.WarehouseID = &id
		}
		out = append(out, row)
	}
	return out, nil
}

// The development catalog supplies simulated origins independently of
// merchant carrier support. Real connections still require country approval.
func eligibleShippingConnection(provider string, carriers []string) bool {
	return provider == "easyship" || provider == "mark8ly_mock_shipengine" || provider == "mark8ly_mock_shiprocket" || slices.Contains(carriers, shipping.AdapterProvider(provider))
}

// A paused real account must not silently offer simulated rates.
func realStation(cfg shipping.CarrierConfig) bool {
	if cfg.Provider == "easyship" {
		return carriersecrets.EasyshipReferenceMatches(cfg.APIKey, cfg.TenantID.String(), cfg.StoreID.String())
	}
	return cfg.Provider == "shipengine" && cfg.Mode == "live" && carriersecrets.StationReferenceMatches(cfg.APIKey, cfg.TenantID.String(), cfg.StoreID.String())
}

// An active merchant Easyship connection can quote alongside own delivery
// even where Mark8ly has no managed courier. Manual-only deployments opt out.
func offerConnection(settings delivery.Settings, managed bool, provider string) bool {
	return !settings.ManualDelivery && (settings.Mode != ownMode || managed || provider == "easyship")
}
