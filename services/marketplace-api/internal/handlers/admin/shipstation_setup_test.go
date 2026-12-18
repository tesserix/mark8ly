package admin

import (
	"context"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/stretchr/testify/require"
	"testing"
)

type stationFixture struct {
	count     int
	published bool
}

func (f *stationFixture) Setup(_ context.Context, _ string, _ shipping.Address, opts shipping.SetupOptions) (shipping.ShipStationSetup, error) {
	f.published = opts.PublishWarehouse && (!opts.RequireCarrier || f.count > 0)
	return shipping.ShipStationSetup{Carriers: f.count, Warehouse: "missing"}, nil
}
func TestShipStationOnboarding(t *testing.T) {
	f := &stationFixture{}
	req := shippingUpsertRequest{Mode: "test", IsActive: true, PublishWarehouse: true}
	_, err := checkStation(t.Context(), f, req, "name", shipping.Address{})
	require.ErrorContains(t, err, "carrier")
	require.False(t, f.published)
	req.IsActive = false
	req.PublishWarehouse = true
	info, err := checkStation(t.Context(), f, req, "name", shipping.Address{})
	require.NoError(t, err)
	require.True(t, f.published)
	require.Zero(t, info.Carriers)
	req.CheckStation = true
	_, err = checkStation(t.Context(), f, req, "name", shipping.Address{})
	require.NoError(t, err)
	require.False(t, f.published)
}
