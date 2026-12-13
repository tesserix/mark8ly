//go:build integration

package shipping

import (
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestManagedAccountsAreIsolatedAndCoexistWithMerchantAccounts(t *testing.T) {
	db := testdb.NewDB(t, "shipping_carrier_configs", "warehouses", "stores")
	catalog, err := NewManagedCatalog(`[{"provider":"shipengine","countries":["AU"],"mode":"test","api_key_parameter":"/mark8ly/development/shipping/shipengine/api-key"}]`, "/mark8ly/development", true)
	require.NoError(t, err)
	repo := WithManagedAccounts(NewRepository(db), db, catalog)
	storeIDs := []uuid.UUID{uuid.New(), uuid.New()}
	tenantIDs := []uuid.UUID{uuid.New(), uuid.New()}
	warehouseIDs := []string{}
	for i, storeID := range storeIDs {
		require.NoError(t, db.Exec(`INSERT INTO stores (id,tenant_id,name,slug,status,country_code,currency_code,timezone,storefront_customer_portal_secret) VALUES (?,?,'Managed shipping test',?,'active','AU','AUD','Australia/Melbourne',?)`, storeID, tenantIDs[i], "managed-"+storeID.String(), uuid.NewString()).Error)
		wh, whErr := warehouse.NewRepository().Upsert(t.Context(), db, warehouse.Warehouse{TenantID: tenantIDs[i].String(), StoreID: storeID.String(), Name: "Default", Line1: "1 Test Road", City: "Melbourne", Region: "VIC", PostalCode: "3000", CountryCode: "AU", Phone: "+61390000000"})
		require.NoError(t, whErr)
		warehouseIDs = append(warehouseIDs, wh.ID)
		cfg, cfgErr := repo.GetCarrierConfig(t.Context(), storeID.String(), "mark8ly_shipengine")
		require.NoError(t, cfgErr)
		require.Equal(t, wh.ID, cfg.WarehouseID.String())
		require.Equal(t, tenantIDs[i], cfg.TenantID)
	}
	own := CarrierConfig{StoreID: storeIDs[0], TenantID: tenantIDs[0], Provider: "shipengine", APIKey: "noop:TEST_synthetic", Mode: "test", Enabled: true}
	require.NoError(t, repo.UpsertCarrierConfig(t.Context(), &own))
	cfgs, err := repo.ListCarrierConfigs(t.Context(), storeIDs[0].String())
	require.NoError(t, err)
	require.Len(t, cfgs, 2)
	require.Equal(t, "mark8ly_shipengine", cfgs[0].Provider)
	require.Equal(t, "shipengine", cfgs[1].Provider)
	other, err := repo.ListCarrierConfigs(t.Context(), storeIDs[1].String())
	require.NoError(t, err)
	require.Len(t, other, 1)
	require.NotEqual(t, cfgs[0].WarehouseID.String(), other[0].WarehouseID.String())
	require.NotEqual(t, cfgs[0].ID, other[0].ID)
	require.Error(t, repo.UpsertCarrierConfig(t.Context(), &cfgs[0]))
	var count int64
	require.NoError(t, db.Table("shipping_carrier_configs").Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Exec("UPDATE stores SET country_code='IN' WHERE id=?", storeIDs[1]).Error)
	_, err = repo.GetCarrierConfig(t.Context(), storeIDs[1].String(), "mark8ly_shipengine")
	require.Error(t, err)
}
