//go:build integration

package storefront_test

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"

	"github.com/mark8ly/marketplace-api/internal/handlers/storefront"
	"github.com/mark8ly/marketplace-api/internal/maintenance"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// While the storefront is in maintenance (#1576), placing an order and buying
// a gift card answer the maintenance 503. Payment webhooks and the Razorpay
// verify callback, which complete orders already placed, keep working, and so
// do shopper reads. Off, nothing is refused for maintenance.
func TestStorefrontCheckoutClosedForMaintenance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.NewDB(t, checkoutTruncateTables...)
	store := seedCheckoutStore(t, db)
	cache := stores.NewSlugCache(stores.NewRepository(db), fakeStoresClient{}, &singleflight.Group{}, 5*time.Minute)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	base := "/api/v1/storefront/stores/" + store.Slug
	cases := []struct {
		method, path string
		closed       bool
	}{
		{"POST", base + "/checkout", true},
		{"POST", base + "/gift-cards/purchase", true},
		{"POST", "/api/v1/webhooks/" + store.Slug + "/razorpay", false},
		{"POST", "/api/v1/legacy-webhooks/stripe", false},
		{"POST", "/api/v1/connect-webhooks/stripe", false},
		{"POST", base + "/orders/00000000-0000-0000-0000-000000000001/verify-payment", false},
		{"GET", base + "/orders/00000000-0000-0000-0000-000000000001", false},
	}
	for _, state := range []maintenance.State{
		{Active: true, Surfaces: []string{maintenance.Storefront}},
		{},
		{Active: true, Surfaces: []string{maintenance.Admin, maintenance.Onboarding}},
	} {
		r := gin.New()
		r.Use(gin.RecoveryWithWriter(io.Discard)) // zero-value handlers panic past the gate
		storefront.RegisterStorefront(r.Group("/api/v1"), storefront.Deps{
			CheckoutHandler:    &storefront.CheckoutHandler{},
			GiftCardHandler:    &storefront.GiftCardStorefrontHandler{},
			OrderDetailHandler: &storefront.OrderDetailHandler{},
			WebhookHandler:     storefront.NewWebhookHandler(db, nil, logger).WithStoreCache(cache),
			SlugCache:          cache,
			Logger:             logger,
			Maintenance:        maintenance.Static(state),
		})
		for _, tc := range cases {
			w := doRequest(t, r, tc.method, tc.path, map[string]any{})
			refused := w.Code == http.StatusServiceUnavailable && strings.Contains(w.Body.String(), `"error":"maintenance"`)
			if want := tc.closed && state.Blocks(maintenance.Storefront); refused != want {
				t.Errorf("%+v %s %s: refused = %v, want %v (status %d %s)", state, tc.method, tc.path, refused, want, w.Code, w.Body.String())
			}
			if refused && w.Header().Get("Retry-After") != "120" {
				t.Errorf("%s: no Retry-After", tc.path)
			}
		}
	}
}
