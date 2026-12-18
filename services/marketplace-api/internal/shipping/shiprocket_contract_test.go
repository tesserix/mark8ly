package shipping

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type rocketTransport func(*http.Request) (int, string)

func (f rocketTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	code, body := f(req)
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: req}, nil
}

func TestShiprocketAPIContract(t *testing.T) {
	ctx := t.Context()
	var logins, bookings int
	client := &http.Client{Transport: rocketTransport(func(r *http.Request) (int, string) {
		require.Equal(t, "apiv2.shiprocket.in", r.URL.Host)
		path := strings.TrimPrefix(r.URL.Path, "/v1/external")
		if path == "/auth/login" {
			require.Empty(t, r.Header.Get("Authorization"))
			logins++
			return 200, `{"token":"test-token"}`
		}
		require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		switch path {
		case "/courier/serviceability/":
			if logins == 1 {
				return 401, ""
			}
			require.Equal(t, "0.700", r.URL.Query().Get("weight"))
			require.Equal(t, "0", r.URL.Query().Get("cod"))
			return 200, `{"status":200,"currency":"INR","data":{"available_courier_companies":[{"courier_company_id":43,"courier_name":"Test Surface","estimated_delivery_days":"4","rate":54.23},{"courier_company_id":44,"courier_name":"Blocked","blocked":1,"rate":100}]}}`
		case "/settings/company/pickup":
			return 200, `{"data":{"shipping_address":[{"pickup_location":"Verified","pin_code":110001,"country":"India","address":"1 Example","city":"Delhi","phone_verified":1}]}}`
		case "/shipments/create/forward-shipment":
			bookings++
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.Equal(t, "Verified", body["pickup_location"])
			require.Equal(t, "120.00", body["sub_total"])
			require.Equal(t, "Prepaid", body["payment_method"])
			require.Equal(t, float64(0), body["request_pickup"])
			if bookings == 1 {
				return 200, `{"status":1,"payload":{"order_created":1,"awb_generated":1,"order_id":123,"shipment_id":12,"courier_company_id":43,"awb_code":"ABC123"}}`
			}
			if bookings == 2 {
				return 200, `{"status":1,"payload":{"order_created":1,"awb_generated":0}}`
			}
			return 401, "private-error"
		case "/courier/track/awb/ABC123":
			return 200, `{"tracking_data":{"track_status":1,"shipment_track":[{"awb_code":"ABC123","shipment_id":12,"current_status":"AWB Assigned"}]}}`
		case "/courier/generate/label":
			return 200, `{"label_created":1,"label_url":"https://untrusted.invalid/file.pdf"}`
		case "/courier/generate/pickup":
			return 200, `{"pickup_status":1,"response":{"pickup_token_number":"ref","pickup_scheduled_date":"2026-12-20 12:00:00"}}`
		default:
			t.Fatal("unexpected endpoint", path)
			return 500, ""
		}
	})}
	c := newShiprocketCarrier("user@example.invalid", "fixture", client, false)
	a := Address{CountryCode: "IN", PostalCode: "110001", Name: "Test", Phone: "9999999999", Email: "test@example.invalid", Line1: "1 Example", City: "Delhi", Region: "Delhi"}
	it := []ParcelItem{{Title: "Book", SKU: "abc", Quantity: 2, WeightGrams: 350, LengthCM: 10, HeightCM: 2, WidthCM: 8, DeclaredUnitPrice: "60"}}
	rates, err := c.GetRates(ctx, RateRequest{FromAddress: a, ToAddress: a, Items: it, CurrencyCode: "INR"})
	require.NoError(t, err)
	require.Len(t, rates, 1)
	require.Equal(t, "54.23", rates[0].Price.String())
	require.Equal(t, 4, rates[0].EstimatedDays)
	in := ShipmentRequest{OrderID: "123", FromAddress: a, ToAddress: a, Items: it, CurrencyCode: "INR", Service: EncodeSelection("shiprocket", "43", "Test Surface")}
	in.FromAddress.Line1 = "Different"
	_, err = c.CreateShipment(ctx, in)
	require.Error(t, err)
	require.Zero(t, bookings)
	in.FromAddress = a
	ship, err := c.CreateShipment(ctx, in)
	require.NoError(t, err)
	require.Equal(t, "ABC123", ship.TrackingNumber)
	_, _, err = c.FetchLabel(ctx, "ABC123")
	require.Error(t, err)
	pickup, err := c.RequestPickup(ctx, "ABC123")
	require.NoError(t, err)
	require.Equal(t, "ref", pickup.ProviderPickupID)
	for _, id := range []string{"124", "125"} {
		in.OrderID = id
		_, err = c.CreateShipment(ctx, in)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "private-error")
	}
	require.Equal(t, 3, bookings)
	require.Equal(t, 2, logins)
}
