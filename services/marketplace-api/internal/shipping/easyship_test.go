package shipping

import (
	"encoding/json"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"net/http"
	"strings"
	"testing"
)

func TestEasyshipInternational(t *testing.T) {
	key := "sand_" + strings.Repeat("x", 32)
	_, err := NewCarrier("easyship", key, "", "live")
	require.Error(t, err)
	c, err := NewCarrier("easyship", key, "", "test")
	require.NoError(t, err)
	e := c.(*Easyship)
	require.Contains(t, e.SupportedCountries(), "NZ")
	require.Contains(t, e.SupportedCountries(), "BR")
	a := Address{CountryCode: "NZ", City: "Auckland", Line1: "Pickup"}
	b := Address{CountryCode: "JP", City: "Tokyo", Line1: "Delivery"}
	items := []ParcelItem{{Title: "Mug", Quantity: 2, WeightGrams: 350, LengthCM: 10, HeightCM: 8, WidthCM: 8}}
	id := "11111111-1111-4111-8111-111111111111"
	calls := 0
	e.client.Transport = rocketTransport(func(r *http.Request) (int, string) {
		calls++
		require.Equal(t, "public-api-sandbox.easyship.com", r.URL.Host)
		require.Equal(t, "Bearer "+key, r.Header.Get("Authorization"))
		if r.Method == "GET" {
			require.Equal(t, "M8-"+id, r.URL.Query().Get("platform_order_number"))
			return 200, `{"shipments":[]}`
		}
		var payload map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		require.Equal(t, "JP", payload["destination_address"].(map[string]any)["country_alpha2"])
		require.Equal(t, 700., payload["parcels"].([]any)[0].(map[string]any)["total_actual_weight"])
		if r.URL.Path == "/2024-09/rates" {
			return 200, `{"rates":[{"currency":"NZD","total_charge":12.34,"courier_service":{"id":"` + id + `","name":"Express"}},{"currency":"USD","total_charge":2,"courier_service":{"id":"x","name":"Other"}},{"currency":"NZD","courier_service":{"id":"x","name":"Invalid"}}]}`
		}
		require.Equal(t, "/2024-09/shipments", r.URL.Path)
		require.Equal(t, false, payload["shipping_settings"].(map[string]any)["buy_label"])
		require.Equal(t, id, payload["courier_settings"].(map[string]any)["courier_service_id"])
		return 201, `{"shipment":{"easyship_shipment_id":"ES123"}}`
	})
	rates, err := c.GetRates(t.Context(), RateRequest{a, b, items, "NZD"})
	require.NoError(t, err)
	require.Len(t, rates, 1)
	require.Equal(t, "12.34", rates[0].Price.String())
	order := PaidOrder{ShipmentRequest: ShipmentRequest{OrderID: id, FromAddress: a, ToAddress: b, Items: items, CurrencyCode: "NZD", Service: EncodeSelection("easyship", id, "Express")}, UnitPrices: []decimal.Decimal{decimal.NewFromInt(20)}}
	out, err := e.ExportOrder(t.Context(), order)
	require.NoError(t, err)
	require.Equal(t, "ES123", out.ID)
	require.Equal(t, 3, calls)
	e.client.Transport = rocketTransport(func(r *http.Request) (int, string) {
		require.Equal(t, "GET", r.Method)
		return 200, `{"shipments":[{"easyship_shipment_id":"ES123","order_data":{"platform_order_number":"M8-` + id + `"}}]}`
	})
	out, err = e.ExportOrder(t.Context(), order)
	require.NoError(t, err)
	require.Equal(t, "ES123", out.ID)
	e.client.Transport = rocketTransport(func(*http.Request) (int, string) { return 401, key })
	_, err = c.GetRates(t.Context(), RateRequest{a, b, items, "NZD"})
	require.ErrorIs(t, err, ErrCarrierAuthentication)
}

func TestEasyshipCountries(t *testing.T) {
	codes := EasyshipCountries()
	require.GreaterOrEqual(t, len(codes), 249)
	require.NotContains(t, codes, "SU")
	require.NotContains(t, codes, "UK")
	require.Contains(t, codes, "GB")
	require.Contains(t, codes, "HK")
	require.Contains(t, codes, "ZA")
}
