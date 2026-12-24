package shipping

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestShippitQuotesVerifyMerchantOriginAndTranslateUnits(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		require.Equal(t, "Bearer synthetic-shippit-key", r.Header.Get("Authorization"))
		require.Equal(t, "Mark8ly", r.Header.Get("X-Shippit-Platform"))
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/merchant" {
			_, _ = w.Write([]byte(`{"response":{"address_1":"1 Example Street","suburb":"Melbourne","state":"VIC","postcode":"3000","country_code":"AU"}}`))
			return
		}
		require.Equal(t, "/quotes", r.URL.Path)
		require.Equal(t, http.MethodPost, r.Method)
		var body struct {
			Quote struct {
				Services []string `json:"service_levels"`
				Postcode string   `json:"dropoff_postcode"`
				All      bool     `json:"return_all_quotes"`
				Parcels  []struct {
					Qty    int     `json:"qty"`
					Weight float64 `json:"weight"`
					Length float64 `json:"length"`
					Width  float64 `json:"width"`
					Depth  float64 `json:"depth"`
				} `json:"parcel_attributes"`
			} `json:"quote"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "0800", body.Quote.Postcode)
		require.True(t, body.Quote.All)
		require.Len(t, body.Quote.Parcels, 1)
		require.Equal(t, 2, body.Quote.Parcels[0].Qty)
		require.Equal(t, 0.5, body.Quote.Parcels[0].Weight)
		require.Equal(t, 0.3, body.Quote.Parcels[0].Length)
		require.Equal(t, 0.2, body.Quote.Parcels[0].Width)
		require.Equal(t, 0.1, body.Quote.Parcels[0].Depth)
		require.Len(t, body.Quote.Services, 1)
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"response": []any{map[string]any{
			"courier_type": body.Quote.Services[0], "success": true,
			"quotes": []any{map[string]any{"courier_type": "CouriersPlease", "price": 12.34}},
		}}}))
	}))
	t.Cleanup(server.Close)
	carrier, err := NewShippitCarrier("synthetic-shippit-key", "test", nil)
	require.NoError(t, err)
	carrier.baseURL = server.URL
	rates, err := carrier.GetRates(t.Context(), shippitRateRequest())
	require.NoError(t, err)
	require.Equal(t, []string{"/merchant", "/quotes", "/quotes"}, paths)
	require.Len(t, rates, 2)
	require.Equal(t, "12.34", rates[0].Price.String())
	require.Equal(t, "AUD", rates[0].CurrencyCode)
	require.Equal(t, "standard", rates[0].Service)
	require.Equal(t, "CouriersPlease", rates[0].CarrierID)
}

func TestShippitRefusesAnotherWarehouseBeforeQuoting(t *testing.T) {
	quotes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/merchant" {
			quotes++
			t.Error("unexpected quote or mutation")
			return
		}
		_, _ = w.Write([]byte(`{"response":{"address_1":"99 Different Street","suburb":"Sydney","state":"NSW","postcode":"2000","country_code":"AU"}}`))
	}))
	t.Cleanup(server.Close)
	carrier, err := NewShippitCarrier("synthetic-key", "test", nil)
	require.NoError(t, err)
	carrier.baseURL = server.URL
	_, err = carrier.GetRates(t.Context(), shippitRateRequest())
	require.ErrorContains(t, err, "pickup location does not match")
	require.Zero(t, quotes)
}

func TestShippitDoesNotOfferFailedZeroOrMalformedQuotes(t *testing.T) {
	for _, response := range []string{
		`{"response":[{"courier_type":"standard","success":false,"quotes":[{"courier_type":"Courier","price":10}]}]}`,
		`{"response":[{"courier_type":"Courier","success":true,"quotes":[{"price":0}]}]}`,
		`{"response":[{"courier_type":"Courier","success":true,"quotes":[{"price":-1},{"price":null},{"price":"NaN"},{"price":12.345}]}]}`,
		`{"response":null}`, `{"success":false,"response":[]}`, `{"response":[]}`,
	} {
		t.Run(response, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/merchant" {
					_, _ = w.Write([]byte(`{"response":{"address_1":"1 Example Street","suburb":"Melbourne","state":"VIC","postcode":"3000","country_code":"AU"}}`))
					return
				}
				_, _ = w.Write([]byte(response))
			}))
			t.Cleanup(server.Close)
			carrier, err := NewShippitCarrier("synthetic-key", "test", nil)
			require.NoError(t, err)
			carrier.baseURL = server.URL
			rates, err := carrier.GetRates(t.Context(), shippitRateRequest())
			require.Error(t, err)
			require.Empty(t, rates)
		})
	}
}

func TestShippitErrorsDoNotExposeProviderBodiesAndDoNotFollowRedirects(t *testing.T) {
	for _, status := range []int{301, 400, 401, 403, 422, 429, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Location", "/credential-leak")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"error":"synthetic-private-key and customer address"}`))
			}))
			t.Cleanup(server.Close)
			carrier, err := NewShippitCarrier("synthetic-private-key", "test", nil)
			require.NoError(t, err)
			carrier.baseURL = server.URL
			err = carrier.VerifyOrigin(t.Context(), shippitRateRequest().FromAddress)
			require.Error(t, err)
			require.NotContains(t, err.Error(), "synthetic-private-key")
			require.NotContains(t, err.Error(), "customer address")
			require.Equal(t, 1, calls)
		})
	}
}

func TestShippitRejectsInvalidInputBeforeAnyNetworkRequest(t *testing.T) {
	for _, change := range []func(*RateRequest){
		func(r *RateRequest) { r.CurrencyCode = "USD" }, func(r *RateRequest) { r.ToAddress.PostalCode = "800" },
		func(r *RateRequest) { r.ToAddress.CountryCode = "NZ" }, func(r *RateRequest) { r.Items = nil },
		func(r *RateRequest) { r.Items[0].Quantity = 1001 }, func(r *RateRequest) { r.Items[0].WeightGrams = 0 },
		func(r *RateRequest) { r.Items[0].WidthCM = 0 },
	} {
		carrier, err := NewShippitCarrier("synthetic-key", "test", nil)
		require.NoError(t, err)
		carrier.baseURL = "http://must-not-be-called.invalid"
		request := shippitRateRequest()
		change(&request)
		_, err = carrier.GetRates(t.Context(), request)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "provider request failed")
	}
	for _, key := range []string{"", " leading-space", "newline\nkey", strings.Repeat("a", 4097)} {
		_, err := NewShippitCarrier(key, "test", nil)
		require.Error(t, err)
	}
	_, err := NewShippitCarrier("synthetic-key", "live", nil)
	require.ErrorContains(t, err, "staging")
}

func TestShippitContextCancellationAndResponseLimit(t *testing.T) {
	carrier, err := NewShippitCarrier("synthetic-key", "test", nil)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = carrier.VerifyOrigin(ctx, shippitRateRequest().FromAddress)
	require.ErrorIs(t, err, context.Canceled)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(strings.Repeat("x", 1024*1024+1))) }))
	t.Cleanup(server.Close)
	carrier.baseURL = server.URL
	err = carrier.VerifyOrigin(t.Context(), shippitRateRequest().FromAddress)
	require.ErrorContains(t, err, "invalid provider response")
}

func shippitRateRequest() RateRequest {
	return RateRequest{
		FromAddress:  Address{Line1: "1 Example Street", City: "Melbourne", Region: "VIC", PostalCode: "3000", CountryCode: "AU"},
		ToAddress:    Address{Line1: "2 Example Street", City: "Darwin", Region: "NT", PostalCode: "0800", CountryCode: "AU"},
		CurrencyCode: "AUD",
		Items:        []ParcelItem{{Quantity: 2, WeightGrams: 500, LengthCM: 30, WidthCM: 20, HeightCM: 10}},
	}
}

func TestShippitQuotesRespectReturnedServiceLevel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/merchant" {
			_, _ = w.Write([]byte(`{"response":{"address_1":"1 Example Street","suburb":"Melbourne","state":"VIC","postcode":"3000","country_code":"AU"}}`))
			return
		}
		// The documented return_all_quotes response identifies the service on the group.
		_, _ = w.Write([]byte(`{"response":[
			{"courier_type":"CouriersPlease","service_level":"standard","success":true,"quotes":[{"price":27}]},
			{"courier_type":"eParcelExpress","service_level":"express","success":true,"quotes":[{"price":30.40}]},
			{"courier_type":"Priority","service_level":"priority","success":true,"quotes":[{"price":45}]}
		]}`))
	}))
	t.Cleanup(server.Close)
	carrier, err := NewShippitCarrier("synthetic-key", "test", nil)
	require.NoError(t, err)
	carrier.baseURL = server.URL
	rates, err := carrier.GetRates(t.Context(), shippitRateRequest())
	require.NoError(t, err)
	require.Len(t, rates, 2)
	require.Equal(t, "standard", rates[0].Service)
	require.Equal(t, "CouriersPlease", rates[0].CarrierID)
	require.Equal(t, "27.00", rates[0].Price.StringFixed(2))
	require.Equal(t, "express", rates[1].Service)
	require.Equal(t, "eParcelExpress", rates[1].CarrierID)
	require.Equal(t, "30.40", rates[1].Price.StringFixed(2))
}

func TestShippitVerifyOriginNamesMismatchedFieldsAndAcceptsNumericPostcode(t *testing.T) {
	merchant := func(body string) *ShippitCarrier {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(server.Close)
		carrier, err := NewShippitCarrier("synthetic-key", "test", nil)
		require.NoError(t, err)
		carrier.baseURL = server.URL
		return carrier
	}
	from := shippitRateRequest().FromAddress

	// Postcode as a JSON number still matches.
	ok := merchant(`{"response":{"address_1":"1 Example Street","suburb":"Melbourne","state":"VIC","postcode":3000,"country_code":"AU"}}`)
	require.NoError(t, ok.VerifyOrigin(t.Context(), from))

	// A full state name in the warehouse matches Shippit's abbreviation.
	full := from
	full.Region = "Victoria"
	require.NoError(t, ok.VerifyOrigin(t.Context(), full))

	bad := merchant(`{"response":{"address_1":"1 Example Street","suburb":"Southbank","state":"NSW","postcode":"3000","country_code":"AU"}}`)
	err := bad.VerifyOrigin(t.Context(), from)
	var mismatch *ShippitAddressMismatch
	require.ErrorAs(t, err, &mismatch)
	require.Equal(t, []string{"suburb", "state"}, mismatch.Fields)
	require.NotContains(t, err.Error(), "Southbank")
}

func TestShipStationAddressUsesAustralianStateCode(t *testing.T) {
	a := toSEAddress(Address{Line1: "5 Example Place", City: "Kings Park", Region: "New South Wales", PostalCode: "2148", CountryCode: "AU"})
	require.Equal(t, "NSW", a.StateProvince)
	require.Equal(t, "KINGS PARK", a.CityLocality)
	require.Equal(t, "VIC", toSEAddress(Address{Region: "vic", CountryCode: "AU"}).StateProvince)
	// Other countries are untouched.
	require.Equal(t, "California", toSEAddress(Address{Region: "California", CountryCode: "US"}).StateProvince)
}

func TestShipStationOriginMatchesStateNameOrCode(t *testing.T) {
	a := seAddress{AddressLine1: "5 Example Place", CityLocality: "KINGS PARK", StateProvince: "NSW", PostalCode: "2148", CountryCode: "AU"}
	b := a
	b.StateProvince = "New South Wales"
	require.True(t, sameOrigin(a, b))
	b.StateProvince = "VIC"
	require.False(t, sameOrigin(a, b))
}
