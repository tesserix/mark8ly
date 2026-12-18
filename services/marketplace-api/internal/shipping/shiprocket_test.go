package shipping

import (
	"time"

	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/shipping/simulator"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
)

func TestShiprocketDeployment(t *testing.T) {
	const raw = `[{"provider":"shiprocket","mode":"test","simulate":true,"countries":["IN"]}]`
	catalog, err := NewManagedCatalog(raw, "/mark8ly/development", true)
	require.NoError(t, err)
	require.Empty(t, catalog.Parameters())
	require.Empty(t, catalog.ForStore(uuid.New(), uuid.New(), "AU", nil))
	entries := catalog.ForStore(uuid.New(), uuid.New(), "IN", nil)
	require.Len(t, entries, 1)
	require.Equal(t, "mark8ly_mock_shiprocket", entries[0].Provider)
	require.NotEmpty(t, catalog.SimulationReferences()[entries[0].APIKey])
	for _, stage := range []string{"/mark8ly/production", "/mark8ly/staging"} {
		_, err = NewManagedCatalog(raw, stage, true)
		require.Error(t, err)
	}
	for _, invalid := range []string{
		`[{"provider":"shiprocket","mode":"test","simulate":true,"countries":["AU"]}]`,
		`[{"provider":"shiprocket","mode":"test","countries":["IN"],"api_key_parameter":"/mark8ly/development/shipping/key"}]`,
	} {
		_, err = NewManagedCatalog(invalid, "/mark8ly/development", true)
		require.Error(t, err)
	}
	_, err = NewCarrier("shiprocket", "ignored", "", "live")
	require.Error(t, err)
}

func TestShiprocketDomesticQuotes(t *testing.T) {
	const provider = "mark8ly_mock_shiprocket"
	ctx := t.Context()
	c, err := NewCarrier(provider, "TEST_simulation:happy", "", "test")
	require.NoError(t, err)
	r := RateRequest{FromAddress: Address{CountryCode: "IN", PostalCode: "110001"}, ToAddress: Address{CountryCode: "IN", PostalCode: "560001"}, CurrencyCode: "INR", Items: []ParcelItem{{Quantity: 2, WeightGrams: 350}}}
	rates, err := c.GetRates(ctx, r)
	require.NoError(t, err)
	require.Len(t, rates, 2)
	require.Equal(t, "INR", rates[0].CurrencyCode)
	require.True(t, rates[0].Price.IsPositive())
	for _, change := range []func(*RateRequest){
		func(x *RateRequest) { x.FromAddress.CountryCode = "US" },
		func(x *RateRequest) { x.ToAddress.CountryCode = "AU" },
		func(x *RateRequest) { x.CurrencyCode = "USD" },
		func(x *RateRequest) { x.ToAddress.PostalCode = "000000" },
		func(x *RateRequest) { x.FromAddress.PostalCode = "12345" },
		func(x *RateRequest) { x.Items = nil },
	} {
		bad := r
		change(&bad)
		_, err = c.GetRates(ctx, bad)
		require.Error(t, err)
	}
	for _, scenario := range []string{"rate-limit", "unauthorized", "unserviceable", "provider-error", "invalid-address"} {
		other, e := NewCarrier(provider, "TEST_simulation:"+scenario, "", "test")
		require.NoError(t, e)
		_, e = other.GetRates(ctx, r)
		require.Error(t, e)
	}
	for _, s := range []string{EncodeSelection("mark8ly_mock_delhivery", rates[0].CarrierID, rates[0].Service), EncodeSelection(provider, rates[1].CarrierID, rates[0].Service)} {
		_, err = c.CreateShipment(ctx, ShipmentRequest{OrderID: "test", FromAddress: r.FromAddress, ToAddress: r.ToAddress, CurrencyCode: r.CurrencyCode, Items: r.Items, Service: s})
		require.Error(t, err)
	}
}

func TestShiprocketCancellationIsAsynchronous(t *testing.T) {
	c, err := NewCarrier("mark8ly_mock_shiprocket", "TEST_simulation:cancel-denied", "", "test")
	require.NoError(t, err)
	require.ErrorContains(t, c.CancelShipment(t.Context(), simulator.TrackingNumber(time.Now(), []byte("test"))), "cancellation not confirmed")
	_, err = c.GetTracking(t.Context(), "../other")
	require.Error(t, err)
}

func TestShiprocketNeverUsesLiveTransportForSimulation(t *testing.T) {
	c, err := NewCarrier("mark8ly_mock_shiprocket", "TEST_simulation:happy", "", "test")
	require.NoError(t, err)
	req, err := http.NewRequest("GET", "https://apiv2.shiprocket.in/v1/external/settings/company/pickup", nil)
	require.NoError(t, err)
	_, err = c.(*ShiprocketCarrier).client.Do(req)
	require.Error(t, err)
}

func TestShiprocketDedicatedAccount(t *testing.T) {
	for _, pair := range [][2]string{{"", ""}, {"owner", "password"}, {"some@example.invalid", ""}} {
		_, err := NewShiprocketCarrier(pair[0], pair[1])
		require.Error(t, err)
	}
	c, err := NewShiprocketCarrier("user@example.invalid", "credential-fixture")
	require.NoError(t, err)
	require.Equal(t, "https://apiv2.shiprocket.in/v1/external", c.base)
	require.False(t, c.simulated)
	require.Equal(t, []string{"IN"}, c.SupportedCountries())
}
