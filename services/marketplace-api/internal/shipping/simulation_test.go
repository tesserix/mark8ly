package shipping

import (
	"github.com/mark8ly/marketplace-api/internal/shipping/simulator"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestSimulationsExerciseRealAdaptersWithoutCarrierAccounts(t *testing.T) {
	for _, tc := range []struct{ provider, country, currency, postal string }{
		{"shipengine", "AU", "AUD", "3000"},
		{"shipengine", "IN", "INR", "110042"},
		{"shipengine", "IE", "EUR", "D02"},
		{"delhivery", "IN", "INR", "110042"},
		{"shiprocket", "IN", "INR", "110042"},
	} {
		t.Run(tc.provider+"/"+tc.country, func(t *testing.T) {
			provider := "mark8ly_mock_" + tc.provider
			carrier, err := NewCarrier(provider, "TEST_simulation:happy", "", "test")
			require.NoError(t, err)
			var transport *simulator.Transport
			switch c := carrier.(type) {
			case *simulatedShipEngine:
				transport = c.client.Transport.(*simulator.Transport)
			case *ShiprocketCarrier:
				transport = c.client.Transport.(*simulator.Transport)
			case *DelhiveryCarrier:
				transport = c.client.Transport.(*simulator.Transport)
			default:
				t.Fatalf("unexpected simulated adapter %T", carrier)
			}
			now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
			transport.Now = func() time.Time { return now }
			address := Address{Name: "Simulation Warehouse", Line1: "1 Example Road", City: "Test City", Region: "Test Region", PostalCode: tc.postal, CountryCode: tc.country, Phone: "+61390000000", Email: "test@example.com"}
			items := []ParcelItem{{Title: "Simulation parcel", Quantity: 1, WeightGrams: 500}}
			rates, err := carrier.GetRates(t.Context(), RateRequest{FromAddress: address, ToAddress: address, Items: items, CurrencyCode: tc.currency})
			require.NoError(t, err)
			require.NotEmpty(t, rates)
			require.Equal(t, tc.currency, rates[0].CurrencyCode)
			shipment, err := carrier.CreateShipment(t.Context(), ShipmentRequest{OrderID: "SIMULATED-ORDER", FromAddress: address, ToAddress: address, Items: items, Service: EncodeSelection(provider, rates[0].CarrierID, rates[0].Service), CurrencyCode: tc.currency})
			require.NoError(t, err)
			require.Contains(t, shipment.TrackingNumber, "M8SIM-")
			label, ok := carrier.(LabelFetcher)
			require.True(t, ok)
			pdf, contentType, err := label.FetchLabel(t.Context(), shipment.TrackingNumber)
			require.NoError(t, err)
			require.Equal(t, "application/pdf", contentType)
			require.Contains(t, string(pdf), "NOT VALID FOR SHIPPING")
			if tc.provider == "shiprocket" {
				cancellable, e := carrier.CreateShipment(t.Context(), ShipmentRequest{OrderID: "CANCEL", FromAddress: address, ToAddress: address, Items: items, Service: EncodeSelection(provider, rates[0].CarrierID, rates[0].Service), CurrencyCode: tc.currency})
				require.NoError(t, e)
				pickup, err := carrier.(*ShiprocketCarrier).RequestPickup(t.Context(), shipment.TrackingNumber)
				require.NoError(t, err)
				require.Equal(t, "SIMULATION", pickup.ProviderPickupID)
				require.NoError(t, carrier.CancelShipment(t.Context(), cancellable.TrackingNumber))
			}
			for _, status := range []string{"pending", "in_transit", "out_for_delivery", "delivered"} {
				tracking, trackErr := carrier.GetTracking(t.Context(), shipment.TrackingNumber)
				require.NoError(t, trackErr)
				require.Equal(t, status, tracking.Status)
				now = now.Add(time.Minute)
			}
			if tc.provider == "shiprocket" {
				require.Error(t, carrier.CancelShipment(t.Context(), shipment.TrackingNumber))
			} else {
				require.NoError(t, carrier.CancelShipment(t.Context(), shipment.TrackingNumber))
			}
		})
	}
}

func TestSimulationCatalogCannotBeEnabledInProduction(t *testing.T) {
	raw := `[{"provider":"shipengine","countries":["AU"],"mode":"test","simulate":true}]`
	_, err := NewManagedCatalog(raw, "/mark8ly/production", false)
	require.Error(t, err)
	catalog, err := NewManagedCatalog(raw, "/mark8ly/development", true)
	require.NoError(t, err)
	require.Empty(t, catalog.Parameters())
}

func TestSimulationAdverseResponsesAreNotReportedAsSuccess(t *testing.T) {
	address := Address{Name: "Simulation", Line1: "1 Example Road", City: "Test City", PostalCode: "3000", CountryCode: "AU", Phone: "+61390000000"}
	rateRequest := RateRequest{FromAddress: address, ToAddress: address, Items: []ParcelItem{{Quantity: 1, WeightGrams: 500}}, CurrencyCode: "AUD"}
	for _, scenario := range []string{"rate-limit", "unauthorized", "invalid-address", "unserviceable", "provider-error"} {
		carrier, err := NewCarrier("mark8ly_mock_shipengine", "TEST_simulation:"+scenario, "", "test")
		require.NoError(t, err)
		rates, err := carrier.GetRates(t.Context(), rateRequest)
		require.Error(t, err, scenario)
		require.Empty(t, rates)
	}
	happy, err := NewCarrier("mark8ly_mock_shipengine", "TEST_simulation:happy", "", "test")
	require.NoError(t, err)
	rates, err := happy.GetRates(t.Context(), rateRequest)
	require.NoError(t, err)
	shipment, err := happy.CreateShipment(t.Context(), ShipmentRequest{OrderID: "SIMULATED-VOID", FromAddress: address, ToAddress: address, Items: rateRequest.Items, Service: EncodeSelection("mark8ly_mock_shipengine", rates[0].CarrierID, rates[0].Service)})
	require.NoError(t, err)
	refused, err := NewCarrier("mark8ly_mock_shipengine", "TEST_simulation:cancel-denied", "", "test")
	require.NoError(t, err)
	require.Error(t, refused.CancelShipment(t.Context(), shipment.TrackingNumber), "HTTP 200 with approved=false must fail")
}

func TestDelhiveryDocumentedStatusPairs(t *testing.T) {
	for _, tc := range []struct{ kind, status, want string }{
		{"UD", "Manifested", "pending"}, {"UD", "In Transit", "in_transit"}, {"UD", "Dispatched", "out_for_delivery"},
		{"DL", "Delivered", "delivered"}, {"DL", "RTO", "exception"}, {"RT", "In Transit", "exception"},
	} {
		require.Equal(t, tc.want, MapDelhiveryScan(tc.kind, tc.status))
	}
}

func TestSimulatedDelhiveryPickupAndRefusedCancellation(t *testing.T) {
	happy, err := NewCarrier("mark8ly_mock_delhivery", "TEST_simulation:happy", "", "test")
	require.NoError(t, err)
	scheduler, ok := happy.(PickupScheduler)
	require.True(t, ok)
	pickup, err := scheduler.SchedulePickup(t.Context(), PickupRequest{WarehouseName: "m8-simulation", Date: time.Now().AddDate(0, 0, 1), TimeStart: "14:00:00", ExpectedPackageCount: 1})
	require.NoError(t, err)
	require.Equal(t, "100001", pickup.ProviderPickupID)
	denied, err := NewCarrier("mark8ly_mock_delhivery", "TEST_simulation:cancel-denied", "", "test")
	require.NoError(t, err)
	require.Error(t, denied.CancelShipment(t.Context(), "M8SIM-1760000000-0123456789ab"), "HTTP 200 XML Failure must fail")
	duplicate, err := NewCarrier("mark8ly_mock_delhivery", "TEST_simulation:duplicate-pickup", "", "test")
	require.NoError(t, err)
	_, err = duplicate.(PickupScheduler).SchedulePickup(t.Context(), PickupRequest{WarehouseName: "m8-simulation", Date: time.Now().AddDate(0, 0, 1), ExpectedPackageCount: 1})
	require.ErrorIs(t, err, ErrPickupAlreadyScheduled)
}

func TestSimulatedIdenticalParcelsForDifferentOrdersHaveDifferentTracking(t *testing.T) {
	carrier, err := NewCarrier("mark8ly_mock_shipengine", "TEST_simulation:happy", "", "test")
	require.NoError(t, err)
	address := Address{Name: "Simulation", Line1: "1 Example Road", City: "Test City", PostalCode: "3000", CountryCode: "AU", Phone: "+61390000000"}
	items := []ParcelItem{{Quantity: 1, WeightGrams: 500}}
	request := ShipmentRequest{OrderID: "SIM-ORDER-ONE", FromAddress: address, ToAddress: address, Items: items, Service: EncodeSelection("mark8ly_mock_shipengine", "se-sim-au", "auspost_parcel_post")}
	first, err := carrier.CreateShipment(t.Context(), request)
	require.NoError(t, err)
	request.OrderID = "SIM-ORDER-TWO"
	second, err := carrier.CreateShipment(t.Context(), request)
	require.NoError(t, err)
	require.NotEqual(t, first.TrackingNumber, second.TrackingNumber)
}
