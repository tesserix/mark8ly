//go:build integration

package storefront_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/customer"
	"github.com/mark8ly/marketplace-api/internal/handlers/storefront"
	"github.com/mark8ly/marketplace-api/internal/instore"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/outbox"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/watermark"
	"github.com/mark8ly/marketplace-api/internal/wishlist"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

var wmQuiet = slog.New(slog.NewTextHandler(io.Discard, nil))

var wmRoute = regexp.MustCompile(`/media/p/[0-9a-f-]{36}/[0-9a-f]{12}`)

// seedWatermarkMedia gives the store a product with one image, returning the
// product id, media id and the image's original url.
func seedWatermarkMedia(t *testing.T, db *gorm.DB, s *stores.Store) (productID, mediaID, url string) {
	t.Helper()
	productID = uuid.NewString()
	require.NoError(t, db.Exec(
		`INSERT INTO products (id, tenant_id, store_id, handle, title, vendor_id) VALUES (?, ?, ?, ?, 'Mug', ?)`,
		productID, s.TenantID, s.ID, "mug-"+productID[:8], uuid.NewString()).Error)
	mediaID = uuid.NewString()
	url = "https://storage.googleapis.com/b/" + mediaID + ".jpg"
	require.NoError(t, db.Exec(
		`INSERT INTO product_media (id, product_id, url, storage_key, gcs_path_original, media_type) VALUES (?, ?, ?, ?, '', 'image')`,
		mediaID, productID, url, "t/"+mediaID+".jpg").Error)
	return productID, mediaID, url
}

func enableWatermark(t *testing.T, db *gorm.DB, s *stores.Store) {
	t.Helper()
	require.NoError(t, db.Exec(
		`INSERT INTO store_branding (tenant_id, store_id, watermark_enabled, watermark_mark) VALUES (?, ?, true, 'name')`,
		s.TenantID, s.ID).Error)
}

func storedItemImage(t *testing.T, db *gorm.DB, orderID string) *string {
	t.Helper()
	var got *string
	require.NoError(t, db.Raw(`SELECT image_url FROM order_items WHERE order_id = ?`, orderID).Row().Scan(&got))
	return got
}

func TestCheckoutStoresOriginalImageForRouteURL(t *testing.T) {
	r, db, store := setupCheckoutRouter(t)
	_, mediaID, url := seedWatermarkMedia(t, db, store)

	body := map[string]any{
		"idempotency_key": "wm-" + uuid.NewString(),
		"customer_email":  "wm@example.com",
		"items": []map[string]any{{
			"title_snapshot": "Mug", "unit_price": "10.00", "quantity": 1,
			"line_total": "10.00", "currency_code": "EUR",
			"image_url": watermark.RoutePath(watermark.KindProduct, mediaID, "0123456789ab"),
		}},
		"shipping":    map[string]any{"name": "B", "line1": "1 St", "city": "Dublin", "country_code": "IE"},
		"billing":     map[string]any{"name": "B", "line1": "1 St", "city": "Dublin", "country_code": "IE"},
		"subtotal":    "10.00",
		"grand_total": "10.00",
	}
	w := doRequest(t, r, http.MethodPost, "/api/v1/storefront/stores/"+store.Slug+"/checkout", body)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var resp storefront.CheckoutResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))

	got := storedItemImage(t, db, resp.ID)
	require.NotNil(t, got)
	require.Equal(t, url, *got)
}

func TestCheckoutExtStoresOriginalImageForRouteURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.NewDB(t, discountConsumptionTruncateTables...)
	insertNoCarrierCountry(t, db, "Z1")
	store := seedDiscountConsumptionStore(t, db, "Z1")
	productID, mediaID, url := seedWatermarkMedia(t, db, store)
	variantID := uuid.NewString()
	require.NoError(t, db.Exec(
		`INSERT INTO product_variants (id, product_id, store_id, sku, price, currency_code) VALUES (?, ?, ?, ?, 100.00, 'EUR')`,
		variantID, productID, store.ID, "WM-"+variantID[:8]).Error)

	orderSvc := order.NewService(db, order.NewRepository(), outbox.NewRepository(db))
	r := gin.New()
	storefront.RegisterStorefront(r.Group("/api/v1"), storefront.Deps{
		CheckoutExtHandler: storefront.NewCheckoutExtHandler(db, orderSvc, nil, nil, crypto.NoopEncryptor{}, wmQuiet),
		SlugCache:          stores.NewSlugCache(stores.NewRepository(db), fakeStoresClient{}, &singleflight.Group{}, 5*time.Minute),
	})

	body := checkoutExtBody("wm-ext-"+uuid.NewString(), nil, nil)
	item := body["items"].([]map[string]any)[0]
	item["variant_id"] = variantID
	item["image_url"] = watermark.RoutePath(watermark.KindProduct, mediaID, "0123456789ab")
	w := doRequest(t, r, http.MethodPost, "/api/v1/storefront/stores/"+store.Slug+"/checkout", body)
	require.Less(t, w.Code, 300, w.Body.String())
	var resp struct {
		ID string `json:"order_id"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))

	got := storedItemImage(t, db, resp.ID)
	require.NotNil(t, got)
	require.Equal(t, url, *got)
}

// serve runs one handler with the store (and optionally a profile) in context.
func serve(store *stores.Store, profile *customer.CustomerProfile, path, pattern string, h gin.HandlerFunc) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET(pattern, func(c *gin.Context) {
		c.Set("store", store)
		if profile != nil {
			c.Set(storefront.CustomerProfileKey, profile)
		}
		h(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestGetOrderWatermarkedStoreHidesOriginal(t *testing.T) {
	db := testdb.NewTx(t)
	store := seedCheckoutStore(t, db)
	_, _, url := seedWatermarkMedia(t, db, store)
	enableWatermark(t, db, store)

	orderID := uuid.NewString()
	require.NoError(t, db.Exec(
		`INSERT INTO orders (id, tenant_id, store_id, order_number, idempotency_key, customer_email, currency_code, subtotal, grand_total)
		 VALUES (?, ?, ?, ?, ?, 'b@example.com', 'EUR', 10, 10)`,
		orderID, store.TenantID, store.ID, "WM-"+orderID[:8], uuid.NewString()).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO order_items (order_id, title_snapshot, sku_snapshot, unit_price, quantity, line_total, currency_code, image_url)
		 VALUES (?, 'Mug', 'MUG', 10, 1, 10, 'EUR', ?)`, orderID, url).Error)

	h := storefront.NewOrderDetailHandler(db, order.NewRepository(), nil, nil, wmQuiet)
	w := serve(store, nil, "/orders/"+orderID, "/orders/:id", h.GetOrder)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NotContains(t, w.Body.String(), "storage.googleapis.com")
	require.Regexp(t, wmRoute, w.Body.String())
}

type fixedReceipt struct{ url string }

func (f fixedReceipt) Load(context.Context, uuid.UUID, string) (*instore.Receipt, error) {
	u := f.url
	return &instore.Receipt{Lines: []instore.ReceiptLine{{Title: "Mug", ImageURL: &u, Quantity: 1}}}, nil
}

func (fixedReceipt) Resend(context.Context, uuid.UUID, string) error { return nil }

func TestReceiptGetWatermarkedStoreHidesOriginal(t *testing.T) {
	db := testdb.NewTx(t)
	store := seedCheckoutStore(t, db)
	_, _, url := seedWatermarkMedia(t, db, store)
	enableWatermark(t, db, store)

	h := storefront.NewReceiptsHandler(fixedReceipt{url: url}, wmQuiet).WithWatermarks(db)
	w := serve(store, nil, "/receipts/tok", "/receipts/:token", h.Get)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NotContains(t, w.Body.String(), "storage.googleapis.com")
	require.Regexp(t, wmRoute, w.Body.String())
}

func TestWishlistListWatermarkedStoreHidesOriginal(t *testing.T) {
	db := testdb.NewTx(t)
	store := seedCheckoutStore(t, db)
	productID, _, _ := seedWatermarkMedia(t, db, store)
	enableWatermark(t, db, store)

	profile := &customer.CustomerProfile{
		TenantID: uuid.MustParse(store.TenantID), StoreID: uuid.MustParse(store.ID), Email: "wl@example.com",
	}
	require.NoError(t, db.Create(profile).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO wishlists (tenant_id, store_id, customer_id, product_id) VALUES (?, ?, ?, ?)`,
		store.TenantID, store.ID, profile.ID, productID).Error)

	h := storefront.NewWishlistHandler(wishlist.NewRepository(db), wmQuiet).WithWatermarks(db)
	w := serve(store, profile, "/wishlist", "/wishlist", h.List)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NotContains(t, w.Body.String(), "storage.googleapis.com")
	require.Regexp(t, wmRoute, w.Body.String())
}
