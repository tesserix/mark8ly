//go:build integration

package storefront_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/singleflight"

	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/giftcard"
	"github.com/mark8ly/marketplace-api/internal/handlers/storefront"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/outbox"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// F175: an order the gift card covers in full is confirmed at checkout,
// through the webhook's confirm path, and the buyer goes straight to the
// order page. A paid order, or one whose zero comes from the client's own
// discount_total, still goes to the provider.
func TestIntegration_Checkout_ZeroTotalConfirmsWithoutProvider(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	db := testdb.NewDB(t, discountConsumptionTruncateTables...)
	insertNoCarrierCountry(t, db, "Z5")
	store := seedDiscountConsumptionStore(t, db, "Z5")

	orderSvc := order.NewService(db, order.NewRepository(), outbox.NewRepository(db))
	giftCardSvc := giftcard.NewService(db, giftcard.NewRepository(), logger)
	webhooks := storefront.NewWebhookHandler(db, orderSvc, logger)
	r := gin.New()
	storefront.RegisterStorefront(r.Group("/api/v1"), storefront.Deps{
		CheckoutExtHandler: storefront.NewCheckoutExtHandler(db, orderSvc, nil, giftCardSvc, crypto.NoopEncryptor{}, logger).
			WithPaidOrderConfirmer(webhooks.ConfirmPaid),
		SlugCache: stores.NewSlugCache(stores.NewRepository(db), fakeStoresClient{}, &singleflight.Group{}, 5*time.Minute),
	})

	code, err := giftcard.GenerateCode()
	require.NoError(t, err)
	card := giftcard.GiftCard{
		TenantID: uuid.MustParse(store.TenantID), StoreID: uuid.MustParse(store.ID), Code: code,
		InitialBalance: decimal.NewFromInt(500), CurrentBalance: decimal.NewFromInt(500),
		CurrencyCode: "EUR", Status: giftcard.StatusActive,
	}
	require.NoError(t, db.Create(&card).Error)

	type resp struct {
		OrderID     string          `json:"order_id"`
		RedirectURL string          `json:"payment_redirect_url"`
		Total       decimal.Decimal `json:"total"`
	}
	variantID := insertVariantWithStock(t, db, store.TenantID, store.ID, 10)
	require.NoError(t, db.Exec(`UPDATE product_variants SET price = 100 WHERE id = ?`, variantID).Error)
	checkout := func(body map[string]any) (resp, order.Order) {
		body["items"].([]map[string]any)[0]["variant_id"] = variantID
		b, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/storefront/stores/"+store.Slug+"/checkout", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://shop.example")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Contains(t, []int{http.StatusCreated, http.StatusOK}, w.Code, w.Body.String())
		var out resp
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		var o order.Order
		require.NoError(t, db.First(&o, "id = ?", out.OrderID).Error)
		return out, o
	}

	// Gift card covers the whole A$100.
	key := "zero-" + uuid.NewString()
	got, o := checkout(checkoutExtBody(key, &code, nil))
	require.True(t, got.Total.IsZero())
	require.Equal(t, "https://shop.example/orders/"+got.OrderID+"?payment=success", got.RedirectURL)
	require.Equal(t, string(order.OrderStatusConfirmed), o.Status)
	require.Equal(t, string(order.PaymentStatusPaid), o.PaymentStatus)
	var n int64
	require.NoError(t, db.Table("payment_transactions").Where("order_id = ?", got.OrderID).Count(&n).Error)
	require.Zero(t, n, "no provider session for a zero-total order")
	require.NoError(t, db.Table("outbox_events").Where("aggregate_id = ? AND event_type = ?", got.OrderID, outbox.EventOrderConfirmed).Count(&n).Error)
	require.EqualValues(t, 1, n, "order.confirmed queued once")

	// A retry with the same key reuses the order: no second debit or confirm.
	again, _ := checkout(checkoutExtBody(key, &code, nil))
	require.Equal(t, got.OrderID, again.OrderID)
	var reloaded giftcard.GiftCard
	require.NoError(t, db.First(&reloaded, "id = ?", card.ID).Error)
	require.Equal(t, "400", reloaded.CurrentBalance.String(), "gift card debited once")
	require.NoError(t, db.Table("gift_card_transactions").Where("gift_card_id = ?", card.ID).Count(&n).Error)
	require.EqualValues(t, 1, n)
	require.NoError(t, db.Table("outbox_events").Where("aggregate_id = ? AND event_type = ?", got.OrderID, outbox.EventOrderConfirmed).Count(&n).Error)
	require.EqualValues(t, 1, n, "no second confirm")

	// A paid order still goes to the provider (none is set up here, so no redirect).
	got, o = checkout(checkoutExtBody("paid-"+uuid.NewString(), nil, nil))
	require.Equal(t, "100", got.Total.String())
	require.Empty(t, got.RedirectURL)
	require.Equal(t, string(order.OrderStatusPending), o.Status)

	// A zero made by the client's own discount_total is not confirmed.
	forged := checkoutExtBody("forged-"+uuid.NewString(), nil, nil)
	forged["discount_total"] = "100.00"
	got, o = checkout(forged)
	require.True(t, got.Total.IsZero())
	require.Empty(t, got.RedirectURL)
	require.Equal(t, string(order.OrderStatusPending), o.Status)
	require.Equal(t, string(order.PaymentStatusPending), o.PaymentStatus)
}
