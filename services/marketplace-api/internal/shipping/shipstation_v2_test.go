package shipping

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShipStationV2Rates(t *testing.T) {
	for _, tc := range []struct{ mode, key string }{{"test", "TEST_fixture"}, {"live", "fixture"}} {
		t.Run(tc.mode, func(t *testing.T) {
			adapter, err := NewCarrier("mark8ly_shipengine", tc.key, "", tc.mode)
			require.NoError(t, err)
			require.Equal(t, "shipengine", adapter.ProviderName())
			c := adapter.(*ShipStationV2Carrier)
			assert.Equal(t, "https://api.shipstation.com", c.baseURL)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, tc.key, r.Header.Get("API-Key"))
				switch r.Method + " " + r.URL.Path {
				case "GET /v2/carriers":
					w.WriteHeader(http.StatusMultiStatus)
					fmt.Fprint(w, `{"carriers":[{"carrier_id":"se-1","connection_status":"approved"},{"carrier_id":"se-2","connection_status":"pending_approval"},{"carrier_id":"se-3","disabled_by_billing_plan":true},{"carrier_id":"se-4","send_rates":false}]}`)
				case "POST /v2/rates":
					var req seRateRequest
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
					assert.Equal(t, []string{"se-1"}, req.RateOptions.CarrierIDs)
					assert.Equal(t, "quick", req.RateOptions.RateType)
					fmt.Fprint(w, `{"rate_response":{"status":"completed","rates":[
     {"carrier_id":"se-1","carrier_code":"ups","service_code":"ups_ground","validation_status":"valid","shipping_amount":{"currency":"usd","amount":10.10},"confirmation_amount":{"currency":"usd","amount":0.35},"other_amount":{"currency":"usd","amount":0.03},"insurance_amount":{"currency":"usd","amount":1.01}},
     {"carrier_id":"se-1","service_code":"invalid","validation_status":"invalid","shipping_amount":{"currency":"usd","amount":2}},
     {"carrier_id":"se-1","service_code":"mixed","shipping_amount":{"currency":"usd","amount":3},"other_amount":{"currency":"eur","amount":1}},
     {"carrier_id":"se-1","service_code":"missing_price"},
     {"carrier_id":"se-2","service_code":"unavailable","shipping_amount":{"currency":"usd","amount":9}}
     ]}}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			c.baseURL = server.URL
			rates, err := c.GetRates(t.Context(), RateRequest{CurrencyCode: "USD", Items: []ParcelItem{{Quantity: 1, WeightGrams: 500}}})
			require.NoError(t, err)
			require.Len(t, rates, 1)
			assert.Equal(t, "11.49", rates[0].Price.StringFixed(2))
			assert.Equal(t, "USD", rates[0].CurrencyCode)
			assert.Equal(t, "ups_ground", rates[0].Service)
		})
	}
}

func TestShipStationV2RejectsUnsafeLabelLookup(t *testing.T) {
	for _, payload := range []string{
		`{"labels":[{"label_id":"se-1","tracking_number":"OTHER"}]}`,
		`{"labels":[{"label_id":"se-1","tracking_number":"TRACK"},{"label_id":"se-2","tracking_number":"TRACK"}]}`,
		`{"labels":[{"label_id":"se-1","tracking_number":"TRACK"}],"total":2}`,
		`{"labels":[{"label_id":"../bad","tracking_number":"TRACK"}]}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			assert.Equal(t, "/v2/labels", r.URL.Path)
			fmt.Fprint(w, payload)
		}))
		c := newShipStationV2Carrier("TEST_fixture")
		c.baseURL = server.URL
		require.Error(t, c.CancelShipment(t.Context(), "TRACK"))
		server.Close()
	}
}

func TestShipStationV2LabelResult(t *testing.T) {
	for _, status := range []string{"processing", "error", "voided", "completed"} {
		t.Run(status, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "POST", r.Method)
				assert.Equal(t, "/v2/labels", r.URL.Path)
				var body map[string]any
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.Equal(t, "pdf", body["label_format"])
				assert.Equal(t, "url", body["label_download_type"])
				fmt.Fprintf(w, `{"label_id":"se-123","status":%q,"tracking_number":"TRACK","label_download":{"pdf":"https://api.shipstation.com/v2/downloads/1/label.pdf"}}`, status)
			}))
			defer server.Close()
			c := newShipStationV2Carrier("TEST_fixture")
			c.baseURL = server.URL
			label, err := c.CreateShipment(t.Context(), ShipmentRequest{Service: "ups_ground"})
			if status != "completed" {
				require.Error(t, err)
				require.Nil(t, label)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "se-123", label.ProviderShipmentID)
			require.Equal(t, "TRACK", label.TrackingNumber)
		})
	}
}

func TestShipStationV2AuthErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		fmt.Fprint(w, "private response")
	}))
	defer server.Close()
	c := newShipStationV2Carrier("TEST_fixture")
	c.baseURL = server.URL
	_, err := c.GetRates(t.Context(), RateRequest{})
	require.ErrorIs(t, err, ErrCarrierAuthentication)
	require.NotContains(t, err.Error(), "private response")
}

func TestShipStationV2SimulatedReturnLabel(t *testing.T) {
	c, err := NewCarrier("mark8ly_mock_shipengine", "TEST_simulation:happy", "", "test")
	require.NoError(t, err)
	a := Address{Name: "Sample Buyer", Line1: "1 Example Road", City: "Melbourne", PostalCode: "3000", CountryCode: "AU"}
	forward, err := c.CreateShipment(t.Context(), ShipmentRequest{OrderID: "SIM-RETURN", FromAddress: a, ToAddress: a, Items: []ParcelItem{{Quantity: 1, WeightGrams: 500}}, Service: EncodeSelection("mark8ly_mock_shipengine", "se-sim-au", "auspost_parcel_post")})
	require.NoError(t, err)
	reverse, err := c.(ReverseShipmentCreator).CreateReverseShipment(t.Context(), ReverseShipmentRequest{OriginalTrackingNumber: forward.TrackingNumber})
	require.NoError(t, err)
	require.NotEqual(t, forward.TrackingNumber, reverse.TrackingNumber)
	require.Equal(t, "return", reverse.Service)
	_, err = c.GetTracking(t.Context(), reverse.TrackingNumber)
	require.NoError(t, err)
}

func TestShipStationV2NeverForwardsKeyOnRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("followed carrier redirect") }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	c := newShipStationV2Carrier("TEST_fixture")
	c.baseURL = server.URL
	_, err := c.GetRates(t.Context(), RateRequest{})
	require.Error(t, err)
}

func TestShipStationV2LabelSendsOrderNumberAndExplainsRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Shipment map[string]any `json:"shipment"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "M-AUS-1", body.Shipment["shipment_number"])
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"errors":[{"message":"Insufficient funds.\n"},{"message":"Insufficient funds."}]}`)
	}))
	defer server.Close()
	c := newShipStationV2Carrier("TEST_fixture")
	c.baseURL = server.URL
	_, err := c.CreateShipment(t.Context(), ShipmentRequest{OrderNumber: "M-AUS-1", Service: "aramex_standard"})
	var rejected *CarrierRejection
	require.ErrorAs(t, err, &rejected)
	assert.Equal(t, "Insufficient funds.", rejected.Reason)
}

func TestShipStationV2RateNameAndEstimate(t *testing.T) {
	mon := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	r := seRate{CarrierName: "CouriersPlease", ServiceType: "Parcel", EstimatedDelivery: "2026-12-24T00:00:00Z"}
	assert.Equal(t, "CouriersPlease · Parcel", r.name())
	assert.Equal(t, 3, r.days(mon))
	assert.Equal(t, 1, seRate{EstimatedDelivery: "2026-12-28T00:00:00Z"}.days(time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)), "weekend skipped")
	assert.Equal(t, 2, seRate{DeliveryDays: 2, EstimatedDelivery: "2027-01-30T00:00:00Z"}.days(mon), "delivery_days wins")
	assert.Equal(t, 0, seRate{}.days(mon))
	assert.Equal(t, "Aramex", seRate{CarrierName: "Aramex", ServiceType: "Aramex"}.name())
}
