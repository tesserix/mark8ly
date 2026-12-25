//go:build integration

package storefront

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// F195: TaxJar needs the seller's origin (state, ZIP, city) to know the store
// has nexus. A US store whose only active carrier config has no warehouse
// linked (own courier, or ShipStation saved without publishing the
// warehouse) sent no origin at all, so TaxJar answered $0 tax.
func TestIntegration_SellerAddress_FallsBackToDefaultWarehouse(t *testing.T) {
	db := testdb.NewTx(t)
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)

	repo := warehouse.NewRepository()
	_, err := repo.Create(context.Background(), db, warehouse.Warehouse{
		TenantID: tenantID.String(), StoreID: storeID.String(), Name: "New York",
		Line1: "350 5th Avenue", City: "New York", Region: "NY", PostalCode: "10118",
		CountryCode: "US", Phone: "2125550100", IsDefault: true,
	})
	require.NoError(t, err)

	h := &CheckoutExtHandler{db: db, warehouseRepo: repo}
	got := h.sellerAddress(context.Background(), &stores.Store{ID: storeID.String(), CountryCode: "US"})

	require.Equal(t, "US", got.CountryCode)
	require.Equal(t, "NY", got.Region)
	require.Equal(t, "10118", got.PostalCode)
	require.Equal(t, "New York", got.City)
	require.Equal(t, "350 5th Avenue", got.Line1)
}
