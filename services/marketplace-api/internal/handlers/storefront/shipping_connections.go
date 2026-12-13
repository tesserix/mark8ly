package storefront

import (
	"context"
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
	for _, cfg := range configs {
		if !cfg.Enabled {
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
