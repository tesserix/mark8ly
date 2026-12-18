package shipping

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestShipEngineLabelUsesSelectedCarrierAndService(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v2/carriers" {
			_, _ = w.Write([]byte(`{"carriers":[{"carrier_id":"se-selected"}]}`))
			return
		}
		require.Equal(t, "/v2/labels", r.URL.Path)
		var body struct {
			Shipment struct {
				CarrierID string `json:"carrier_id"`
				Service   string `json:"service_code"`
			} `json:"shipment"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "se-selected", body.Shipment.CarrierID)
		require.Equal(t, "auspost_parcel", body.Shipment.Service)
		_, _ = w.Write([]byte(`{"status":"completed","label_id":"test-label","tracking_number":"test-tracking","service_code":"auspost_parcel","label_download":{"pdf":"https://example.com/test.pdf"}}`))
	}))
	defer server.Close()
	carrier := newShipStationV2Carrier("synthetic-test-key")
	carrier.baseURL = server.URL
	_, err := carrier.CreateShipment(t.Context(), ShipmentRequest{Service: EncodeSelection("mark8ly_shipengine", "se-selected", "auspost_parcel")})
	require.NoError(t, err)
}
