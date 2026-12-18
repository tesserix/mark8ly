package simulator

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSimulationRejectsRequestsOutsideItsOwnHost(t *testing.T) {
	transport, err := New("shipengine", "happy")
	require.NoError(t, err)
	request, _ := http.NewRequest(http.MethodGet, "https://api.shipstation.com/v2/carriers", nil)
	_, err = transport.RoundTrip(request)
	require.Error(t, err, "simulations must never fall through to live network")
}

func TestShipEngineSimulationValidatesNativeLabelContract(t *testing.T) {
	transport, err := New("shipengine", "happy")
	require.NoError(t, err)
	request, _ := http.NewRequest(http.MethodPost, "https://simulation.shipengine.invalid/v2/labels", strings.NewReader(`{"shipment":{"service_code":"auspost_parcel_post"}}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("API-Key", "TEST_simulation")
	response, err := transport.RoundTrip(request)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, 400, response.StatusCode)
	var body map[string]any
	require.NoError(t, json.NewDecoder(response.Body).Decode(&body))
	require.Contains(t, body, "errors")
}

func TestDelhiverySimulationRequiresFormEncodedManifest(t *testing.T) {
	transport, err := New("delhivery", "happy")
	require.NoError(t, err)
	request, _ := http.NewRequest(http.MethodPost, "https://simulation.delhivery.invalid/api/cmu/create.json", strings.NewReader(`{"shipments":[]}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Token TEST_simulation")
	response, err := transport.RoundTrip(request)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, 400, response.StatusCode)
}

func TestSimulatedTrackingSurvivesNewTransportInstances(t *testing.T) {
	created := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	tracking := TrackingNumber(created, []byte("synthetic-order-one"))
	for _, tc := range []struct {
		age    time.Duration
		status string
	}{{0, "pending"}, {time.Minute, "in_transit"}, {2 * time.Minute, "out_for_delivery"}, {3 * time.Minute, "delivered"}} {
		require.Equal(t, tc.status, TrackingStatus(tracking, created.Add(tc.age)))
	}
	require.Equal(t, "unknown", TrackingStatus("REAL_TRACKING_NUMBER", created))
}
