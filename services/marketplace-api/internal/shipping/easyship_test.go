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
	for _, tc := range []struct{ mode, prefix, host, other string }{
		{"test", "sand_", "public-api-sandbox.easyship.com", "live"},
		{"live", "prod_", "public-api.easyship.com", "test"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			key := tc.prefix + strings.Repeat("x", 32)
			_, err := NewCarrier("easyship", key, "", tc.other)
			require.Error(t, err)
			c, err := NewCarrier("easyship", key, "", tc.mode)
			require.NoError(t, err)
			e := c.(*Easyship)
			require.Contains(t, e.SupportedCountries(), "NZ")
			require.Contains(t, e.SupportedCountries(), "BR")
			a := Address{CountryCode: "NZ", City: "Auckland", Line1: "Pickup"}
			b := Address{CountryCode: "JP", City: "Tokyo", Line1: "Delivery"}
			items := []ParcelItem{{Title: "Mug", EasyshipCategory: "home_decor", DeclaredUnitPrice: "20", Quantity: 2, WeightGrams: 350, LengthCM: 10, HeightCM: 8, WidthCM: 8}}
			id := "11111111-1111-4111-8111-111111111111"
			calls := 0
			e.client.Transport = rocketTransport(func(r *http.Request) (int, string) {
				calls++
				require.Equal(t, tc.host, r.URL.Host)
				require.Equal(t, "application/json", r.Header.Get("Accept"))
				require.Equal(t, "Bearer "+key, r.Header.Get("Authorization"))
				if r.Method == "GET" {
					require.Equal(t, "M8-"+id, r.URL.Query().Get("platform_order_number"))
					return 200, `{"shipments":[]}`
				}
				var payload map[string]any
				require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
				require.Equal(t, "JP", payload["destination_address"].(map[string]any)["country_alpha2"])
				require.Equal(t, 700., payload["parcels"].([]any)[0].(map[string]any)["total_actual_weight"])
				parcel := payload["parcels"].([]any)[0].(map[string]any)
				require.Contains(t, parcel, "items")
				item := parcel["items"].([]any)[0].(map[string]any)
				require.Equal(t, "home_decor", item["category"])
				require.Equal(t, 20., item["declared_customs_value"])
				require.Equal(t, "NZD", item["declared_currency"])
				require.Equal(t, 2., item["quantity"])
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
			order := PaidOrder{ShipmentRequest: ShipmentRequest{OrderID: id, FromAddress: a, ToAddress: b, Items: items, CurrencyCode: "NZD", Service: EncodeSelection("easyship", rates[0].CarrierID, "Express")}, UnitPrices: []decimal.Decimal{decimal.NewFromInt(20)}}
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
		})
	}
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

func TestEasyshipCatalog(t *testing.T) {
	sample := easyshipVariant{Title: "Mug", Price: decimal.NewFromInt(24), Currency: "AUD", Category: "home-decor", Weight: 400, Length: 10, Width: 8, Height: 9}
	parcel, err := sample.parcel(1, "AUD", "live", 500)
	require.NoError(t, err)
	require.Equal(t, "24", parcel.DeclaredUnitPrice)
	require.Equal(t, "home_decor", parcel.EasyshipCategory)
	require.Equal(t, 400, parcel.WeightGrams)
	_, err = sample.parcel(1, "USD", "test", 500)
	require.Error(t, err)
	// F199: an unknown type still quotes in live, declared as the default.
	sample.Category = "candles"
	parcel, err = sample.parcel(1, "AUD", "live", 500)
	require.NoError(t, err)
	require.Equal(t, "home_decor", parcel.EasyshipCategory)
	sample.Width = 0
	parcel, err = sample.parcel(1, "AUD", "test", 500)
	require.NoError(t, err)
	require.Positive(t, parcel.WidthCM)
	sample.Price = decimal.Zero
	_, err = sample.parcel(1, "AUD", "test", 500)
	require.Error(t, err)
}

func TestEasyshipRetriesRateLimitOnceWithoutReplayingShipment(t *testing.T) {
	e, err := NewEasyship("sand_"+strings.Repeat("x", 32), "test", nil)
	require.NoError(t, err)
	calls := 0
	e.client.Transport = rocketTransport(func(*http.Request) (int, string) { calls++; return 429, "{}" })
	var out struct{}
	require.Error(t, e.request(t.Context(), "/rates", map[string]any{}, &out))
	require.Equal(t, 2, calls)
	require.Error(t, e.request(t.Context(), "/shipments", map[string]any{}, &out))
	require.Equal(t, 3, calls)
}

func TestEasyshipSafeFailure(t *testing.T) {
	e, err := NewEasyship("sand_synthetic", "test", rocketTransport(func(*http.Request) (int, string) { return 422, `{"error":"private data"}` }))
	require.NoError(t, err)
	err = e.request(t.Context(), "/rates", struct{}{}, nil)
	require.ErrorContains(t, err, "422")
	require.NotContains(t, err.Error(), "private data")
}

func TestEasyshipLiveRefusesSandboxOrderBeforeLookup(t *testing.T) {
	e, err := NewEasyship("prod_"+"synthetic", "live", rocketTransport(func(*http.Request) (int, string) { t.Fatal("sandbox order reached live Easyship"); return 500, "" }))
	require.NoError(t, err)
	id := "11111111-1111-4111-8111-111111111111"
	_, err = e.ExportOrder(t.Context(), PaidOrder{ShipmentRequest: ShipmentRequest{OrderID: id, Service: EncodeSelection("easyship", id, "Express")}})
	require.Error(t, err)
}

func TestEasyshipLookupNeverCreatesShipment(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	service := EncodeSelection("easyship", id, "Express")
	response := `{"shipments":[]}`
	e, err := NewEasyship("sand_"+"synthetic", "test", rocketTransport(func(r *http.Request) (int, string) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "M8-"+id, r.URL.Query().Get("platform_order_number"))
		return 200, response
	}))
	require.NoError(t, err)
	result, err := e.LookupOrder(t.Context(), id, service)
	require.NoError(t, err)
	require.Empty(t, result.ID)
	response = `{"shipments":[{"easyship_shipment_id":"ES123","order_data":{"platform_order_number":"wrong"}}]}`
	_, err = e.LookupOrder(t.Context(), id, service)
	require.Error(t, err)
	response = `{"shipments":[{"easyship_shipment_id":"ES123","order_data":{"platform_order_number":"M8-` + id + `"},"shipment_state":"created","label_state":"generated","pickup_state":"not_requested"}]}`
	result, err = e.LookupOrder(t.Context(), id, service)
	require.NoError(t, err)
	require.Equal(t, "ES123", result.ID)
	require.Contains(t, result.Status, "Label: generated")
	require.Contains(t, result.Status, "Pickup: not requested")
}

func TestEasyshipStatusChangesWithoutDispatching(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	service := EncodeSelection("easyship", id, "Express")
	state := "not_created"
	e, err := NewEasyship("sand_"+"synthetic", "test", rocketTransport(func(r *http.Request) (int, string) {
		require.Equal(t, http.MethodGet, r.Method)
		return 200, `{"shipments":[{"easyship_shipment_id":"ES123","order_data":{"platform_order_number":"M8-` + id + `"},"shipment_state":"created","delivery_state":"` + state + `","label_state":"generated","pickup_state":"not_requested","trackings":[{"tracking_state":"completed"}]}]}`
	}))
	require.NoError(t, err)
	for _, tc := range []struct{ state, want string }{
		{"not_created", "Label created"}, {"in_transit", "In transit"}, {"out_for_delivery", "Out for delivery"}, {"delivered", "Delivered"}, {"unknown_private_data", "Shipment update unavailable"},
	} {
		state = tc.state
		result, err := e.LookupOrder(t.Context(), id, service)
		require.NoError(t, err)
		require.Equal(t, tc.want, result.DeliveryUpdate)
		require.Contains(t, result.Status, tc.want)
	}
}

func TestEasyshipPickupAndCancellation(t *testing.T) {
	require.Equal(t, "Pickup scheduled", easyDraft{Label: "generated", Pickup: "scheduled"}.deliveryUpdate())
	require.Equal(t, "Shipment cancelled", easyDraft{State: "cancelled", Label: "generated"}.deliveryUpdate())
	require.Equal(t, "Shipment cancelled", easyDraft{Label: "cancelled", State: "created"}.deliveryUpdate())
	require.Equal(t, "Preparing shipment", easyDraft{State: "created", Label: "not_created"}.deliveryUpdate())
}
