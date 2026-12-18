package storefront

import (
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestRealShippingCheckout(t *testing.T) {
	tenant, store := uuid.New(), uuid.New()
	path, _ := carriersecrets.Development.StationParameter(tenant.String(), store.String(), uuid.NewString())
	cfg := shipping.CarrierConfig{TenantID: tenant, StoreID: store, Provider: "shipengine", Mode: "live", APIKey: "ssm://" + path}
	require.True(t, realStation(cfg))
	cfg.Mode = "test"
	require.False(t, realStation(cfg))
	cfg.Mode = "live"
	cfg.APIKey = "dummy"
	require.False(t, realStation(cfg))
}
