//go:build integration

package storefront

import (
	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/outbox"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/stretchr/testify/require"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestSimulatedCheckoutCoexistsWithOwnDeliveryAndPreservesSelection(t *testing.T) {
	for _, tc := range []struct{ country, currency, postal, city, region string }{
		{"AU", "AUD", "3000", "Melbourne", "VIC"},
		{"NZ", "NZD", "6011", "Wellington", "Wellington"},
		{"IN", "INR", "110042", "Delhi", "DL"},
	} {
		t.Run(tc.country, func(t *testing.T) {
			r := setupOwnRig(t)
			require.NoError(t, r.db.Exec("UPDATE shipping_carrier_configs SET is_active=false WHERE store_id=?", r.store.ID).Error)
			r.store.CountryCode = tc.country
			r.store.CurrencyCode = tc.currency
			require.NoError(t, r.db.Exec("UPDATE stores SET country_code=?,currency_code=? WHERE id=?", tc.country, tc.currency, r.store.ID).Error)
			require.NoError(t, r.db.Exec("UPDATE product_variants SET currency_code=? WHERE store_id=?", tc.currency, r.store.ID).Error)
			require.NoError(t, r.db.Exec("UPDATE warehouses SET country_code=?,postal_code=?,region=? WHERE store_id=?", tc.country, tc.postal, tc.region, r.store.ID).Error)
			ownID, _ := r.seedOwnOptions(t, r.store, nil)
			r.setMode(t, r.store, "own")
			catalog, err := shipping.NewManagedCatalog(`[{"provider":"shipengine","countries":["AU","IN","NZ"],"mode":"test","simulate":true}]`, "/mark8ly/development", true)
			require.NoError(t, err)
			secrets := carriersecrets.NewSimulationReader(carriersecrets.NewInlineStore(crypto.NewNoopEncryptor()), catalog.SimulationReferences())
			rates := NewShippingRatesHandler(r.db, crypto.NewNoopEncryptor(), slog.Default()).WithManagedShipping(catalog).WithSecretStore(secrets).WithDelivery(r.dsvc)
			checkout := NewCheckoutExtHandler(r.db, order.NewService(r.db, order.NewRepository(), outbox.NewRepository(r.db)), nil, nil, crypto.NewNoopEncryptor(), slog.Default()).WithManagedShipping(catalog).WithSecretStore(secrets).WithDelivery(r.dsvc)
			router := gin.New()
			router.Use(func(c *gin.Context) { c.Set("store", r.store) })
			router.POST("/rates", rates.GetRates)
			router.POST("/checkout", checkout.Checkout)
			body := rateRequestBody(r.variantID, 1)
			body["ship_to"] = map[string]any{"line1": "1 Example Road", "city": tc.city, "region": tc.region, "postal_code": tc.postal, "country_code": tc.country}
			quotes := ratesData(t, ownPost(t, router, "/rates", body))
			require.Len(t, quotes, 3)
			require.Equal(t, "own:"+ownID, quotes[0]["service"])
			var selection string
			for _, quote := range quotes {
				if strings.HasPrefix(quote["service"].(string), "ship:v1:") {
					selection = quote["service"].(string)
					require.Equal(t, true, quote["simulation"])
					break
				}
			}
			require.NotEmpty(t, selection)
			require.Equal(t, tc.currency, quotes[1]["currency_code"])
			r.dsvc.WithManualDelivery(true)
			manual := ratesData(t, ownPost(t, router, "/rates", body))
			require.Len(t, manual, 1)
			require.Equal(t, "own:"+ownID, manual[0]["service"])
			r.dsvc.WithManualDelivery(false)
			checkoutBody := ownCheckoutBody(r.variantID, selection, 1)
			checkoutBody["shipping_address"] = map[string]any{"name": "Simulation Buyer", "line1": "1 Example Road", "city": tc.city, "region": tc.region, "postal_code": tc.postal, "country_code": tc.country, "phone": "+61390000000"}
			checkoutBody["items"].([]map[string]any)[0]["currency_code"] = tc.currency
			checkoutBody["shipping_total"] = "0.01"
			response := ownPost(t, router, "/checkout", checkoutBody)
			require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
			stored := loadOwnOrder(t, r.db, r.store.ID)
			require.Equal(t, "7.95", stored.ShippingTotal.StringFixed(2), "client shipping price must be ignored")
			require.Equal(t, "mark8ly_mock_shipengine", *stored.ShippingCarrier)
			require.Equal(t, selection, *stored.ShippingService)
			connection, carrier, service, err := shipping.DecodeSelection(selection)
			require.NoError(t, err)
			checkoutBody["shipping_service"] = shipping.EncodeSelection(connection, carrier, service+"_unavailable")
			response = ownPost(t, router, "/checkout", checkoutBody)
			require.NotEqual(t, http.StatusCreated, response.Code, "unavailable service must never charge the first rate")
		})
	}
}
