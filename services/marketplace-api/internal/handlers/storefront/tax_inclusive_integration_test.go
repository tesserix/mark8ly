//go:build integration

package storefront_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/singleflight"

	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/handlers/storefront"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/outbox"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// Migration 000220 marks the VAT/GST countries; Canada, the US and India
// keep adding tax at checkout (F153). 000222 opens Belgium and Singapore
// inclusive and Hong Kong, which has no sales tax, exclusive. 000223 opens
// the Easyship countries inclusive, except Malaysia (no retail sales tax).
func TestIntegration_PricesIncludeTax_Seeded(t *testing.T) {
	db := testdb.NewDB(t)
	want := map[string]bool{"AU": true, "NZ": true, "GB": true, "IE": true, "DE": true, "FR": true,
		"IT": true, "ES": true, "NL": true, "CA": false, "US": false, "IN": false, "SG": true, "BE": true, "HK": false, "MY": false, "TH": true,
		"SE": true, "JP": true, "CH": true, "MX": true}
	for cc, incl := range want {
		var got []bool
		require.NoError(t, db.Raw(`SELECT prices_include_tax FROM supported_countries WHERE country_code = ?`, cc).Scan(&got).Error)
		if len(got) == 0 {
			continue // not seeded in this database
		}
		require.Equal(t, incl, got[0], cc)
	}
}

// An inclusive store (AU-like, 10% GST) charges the subtotal and records
// the GST inside it; a discount_total the client sends is ignored (only
// coupons and points discount at checkout); an exclusive flat store (CA-like) and an India
// GST store still add their tax.
func TestIntegration_Checkout_TaxInclusiveTotals(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.NewDB(t, discountConsumptionTruncateTables...)
	seed := func(code, strategy string, rate float64, inclusive bool) *stores.Store {
		require.NoError(t, db.Exec(`
			INSERT INTO supported_countries
				(country_code, name, currency_code, region, payment_providers, shipping_carriers, tax_strategy, tax_rate, prices_include_tax, is_active)
			VALUES (?, 'Test', 'EUR', 'test', ?, ?, ?, ?, ?, true)
			ON CONFLICT (country_code) DO UPDATE SET tax_strategy = EXCLUDED.tax_strategy, tax_rate = EXCLUDED.tax_rate,
				prices_include_tax = EXCLUDED.prices_include_tax, is_active = true`,
			code, pq.StringArray{}, pq.StringArray{}, strategy, rate, inclusive).Error)
		t.Cleanup(func() { db.Exec("DELETE FROM supported_countries WHERE country_code = ?", code) })
		return seedDiscountConsumptionStore(t, db, code)
	}
	au := seed("Z7", "flat", 10, true)
	ca := seed("Z8", "flat", 10, false)
	in := seed("Z6", "india_gst", 18, false)

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	orderSvc := order.NewService(db, order.NewRepository(), outbox.NewRepository(db))
	r := gin.New()
	storefront.RegisterStorefront(r.Group("/api/v1"), storefront.Deps{
		CheckoutExtHandler: storefront.NewCheckoutExtHandler(db, orderSvc, nil, nil, crypto.NoopEncryptor{}, logger),
		SlugCache:          stores.NewSlugCache(stores.NewRepository(db), fakeStoresClient{}, &singleflight.Group{}, 5*time.Minute),
	})

	type result struct {
		Total, Tax decimal.Decimal
		Inclusive  bool
		Order      order.Order
	}
	checkout := func(s *stores.Store) result {
		variantID := insertVariantWithStock(t, db, s.TenantID, s.ID, 10)
		require.NoError(t, db.Exec(`UPDATE product_variants SET price = 34.95 WHERE id = ?`, variantID).Error)
		body := checkoutExtBody("incl-"+uuid.NewString(), nil, nil)
		body["items"] = []map[string]any{{"title_snapshot": "Candle", "sku_snapshot": "C-1", "variant_id": variantID, "unit_price": "34.95",
			"quantity": 2, "line_total": "69.90", "currency_code": "EUR"}}
		body["subtotal"] = "69.90"
		body["discount_total"] = "69.90" // forged: must not discount
		w := doRequest(t, r, http.MethodPost, "/api/v1/storefront/stores/"+s.Slug+"/checkout", body)
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		var out struct {
			OrderID   string          `json:"order_id"`
			Total     decimal.Decimal `json:"total"`
			TaxTotal  decimal.Decimal `json:"tax_total"`
			Inclusive bool            `json:"tax_inclusive"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		var o order.Order
		require.NoError(t, db.First(&o, "id = ?", out.OrderID).Error)
		return result{out.Total, out.TaxTotal, out.Inclusive, o}
	}

	got := checkout(au) // A$69.90 paid, the forged discount ignored; 69.90/11 = 6.35 GST inside it
	require.Equal(t, "69.9", got.Total.String(), "AU total = subtotal + shipping; client discount ignored")
	require.Equal(t, "6.35", got.Tax.String())
	require.True(t, got.Inclusive)
	require.True(t, got.Order.TaxInclusive, "order.tax_inclusive")
	require.Equal(t, "69.9", got.Order.GrandTotal.String())

	w := doRequest(t, r, http.MethodPost, "/api/v1/storefront/stores/"+au.Slug+"/tax-preview", map[string]any{
		"items": []map[string]any{{"title_snapshot": "Candle", "sku_snapshot": "C-1", "unit_price": "34.95",
			"quantity": 1, "line_total": "34.95", "currency_code": "EUR"}},
		"shipping_address": map[string]any{"name": "A", "line1": "1 St", "city": "X", "country_code": "AU"},
		"subtotal":         "34.95", "shipping_total": "10.00",
	})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"tax_total":"4.09","tax_inclusive":true,"currency_code":"EUR"}`, w.Body.String(),
		"preview: A$3.18 in the candle + A$0.91 in shipping, flagged inclusive")

	got = checkout(ca) // 10% added on the A$69.90 paid
	require.Equal(t, "76.89", got.Total.String(), "CA still adds tax")
	require.Equal(t, "6.99", got.Tax.String())
	require.False(t, got.Inclusive)
	require.False(t, got.Order.TaxInclusive)

	got = checkout(in) // 18% IGST added on 69.90
	require.Equal(t, "82.48", got.Total.String(), "India unchanged")
	require.Equal(t, "12.58", got.Tax.String())
	require.False(t, got.Order.TaxInclusive)
}
