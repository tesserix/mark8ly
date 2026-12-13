package shipping

import (
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestManagedShippingIncludesAustraliaAndIndiaWithoutMerchantCredentials(t *testing.T) {
	catalog, err := NewManagedCatalog(`[{"provider":"shipengine","countries":["AU"],"mode":"test","api_key_parameter":"/mark8ly/dev/shipping/shipengine/api-key"},{"provider":"delhivery","countries":["IN"],"mode":"test","api_key_parameter":"/mark8ly/dev/shipping/delhivery/api-key"}]`, "/mark8ly/dev", true)
	require.NoError(t, err)
	store, tenant, warehouse := uuid.New(), uuid.New(), uuid.New()
	for _, tc := range []struct{ country, provider string }{{"AU", "mark8ly_shipengine"}, {"IN", "mark8ly_delhivery"}} {
		cfgs := catalog.ForStore(store, tenant, tc.country, &warehouse)
		require.Len(t, cfgs, 1)
		require.Equal(t, tc.provider, cfgs[0].Provider)
		require.Equal(t, store, cfgs[0].StoreID)
		require.Equal(t, tenant, cfgs[0].TenantID)
		require.Equal(t, &warehouse, cfgs[0].WarehouseID)
		require.True(t, cfgs[0].Enabled)
		require.Equal(t, "test", cfgs[0].Mode)
		require.Contains(t, cfgs[0].APIKey, "ssm://")
	}
	require.Empty(t, catalog.ForStore(store, tenant, "ZZ", &warehouse))
}

func TestManagedShippingRejectsUnsafeOrAmbiguousConfiguration(t *testing.T) {
	for _, raw := range []string{
		`[{"provider":"shipengine","countries":["AU"],"mode":"live","api_key_parameter":"/mark8ly/dev/shipping/key"}]`,
		`[{"provider":"shipengine","countries":["AU"],"mode":"test","api_key_parameter":"/mark8ly/prod/shipping/key"}]`,
		`[{"provider":"unknown","countries":["AU"],"mode":"test","api_key_parameter":"/mark8ly/dev/shipping/key"}]`,
		`[{"provider":"delhivery","countries":["AU"],"mode":"test","api_key_parameter":"/mark8ly/dev/shipping/key"}]`,
		`[{"provider":"shipengine","countries":["AU"],"mode":"test","api_key_parameter":"plaintext"}]`,
		`[{"provider":"shipengine","countries":["AU"],"mode":"test","api_key_parameter":"/mark8ly/dev/shipping/../key"}]`,
	} {
		_, err := NewManagedCatalog(raw, "/mark8ly/dev", true)
		require.Error(t, err)
	}
}

func TestManagedConnectionResolverPreservesCarrierCapabilities(t *testing.T) {
	carrier, err := NewCarrier("mark8ly_delhivery", "synthetic-test-key", "", "test")
	require.NoError(t, err)
	require.IsType(t, &DelhiveryCarrier{}, carrier)
	_, ok := carrier.(PickupScheduler)
	require.True(t, ok)
	require.True(t, IsManagedProvider("mark8ly_delhivery"))
	require.False(t, IsManagedProvider("delhivery"))
}

func TestShippingSelectionKeepsConnectionAndCarrierIdentity(t *testing.T) {
	token := EncodeSelection("mark8ly_shipengine", "se-123", "auspost_parcel")
	provider, carrier, service, err := DecodeSelection(token)
	require.NoError(t, err)
	require.Equal(t, "mark8ly_shipengine", provider)
	require.Equal(t, "se-123", carrier)
	require.Equal(t, "auspost_parcel", service)
	provider, carrier, service, err = DecodeSelection("standard")
	require.NoError(t, err)
	require.Empty(t, provider)
	require.Empty(t, carrier)
	require.Equal(t, "standard", service)
	for _, invalid := range []string{"ship:v1:garbage", "ship:v1:", "ship:v1:W10"} {
		_, _, _, err = DecodeSelection(invalid)
		require.Error(t, err)
	}
}

func TestShipEngineModeMustMatchCredentialType(t *testing.T) {
	_, err := NewCarrier("shipengine", "not-a-sandbox-key", "", "test")
	require.Error(t, err)
	_, err = NewCarrier("mark8ly_shipengine", "TEST_synthetic", "", "live")
	require.Error(t, err)
	_, err = NewCarrier("mark8ly_shipengine", "TEST_synthetic", "", "test")
	require.NoError(t, err)
}
