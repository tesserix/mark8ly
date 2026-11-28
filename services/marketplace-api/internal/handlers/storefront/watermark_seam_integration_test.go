//go:build integration

package storefront_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/singleflight"

	"github.com/mark8ly/marketplace-api/internal/category"
	"github.com/mark8ly/marketplace-api/internal/handlers/internalsvc"
	"github.com/mark8ly/marketplace-api/internal/handlers/storefront"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

var seamRoute = regexp.MustCompile(`^/media/([pm])/([0-9a-f-]{36})/([0-9a-f]{12})$`)

// The product API emits /media/<kind>/<id>/<version>; the storefront image
// route asks watermark-source for the current version and 302s on mismatch.
// If the two sides ever compute the version differently, every watermarked
// image redirect-loops. This pins that they agree, through both handlers.
func TestWatermarkVersionSeamProductAPIToWatermarkSource(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.NewDB(t, append([]string{"product_personalisation_fields", "store_branding"}, storefrontTruncateTables...)...)
	const base = "https://cdn.example.com"

	storeID, tenantID := seedStorefrontStore(t, db, "wm-seam", "USD")
	productID := seedProduct(t, db, storeID, tenantID, productOpts{
		Status: product.StatusActive, PublishedAt: pastTime(), Handle: "seam-mug",
	})
	require.NoError(t, db.Exec(
		`INSERT INTO product_media (id, product_id, url, storage_key, gcs_path_original, media_type)
		 VALUES (?, ?, 'https://storage.googleapis.com/b/seam.jpg', 'tenants/t/seam.jpg', '', 'image')`,
		uuid.New(), productID).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO product_personalisation_fields
		   (id, tenant_id, store_id, product_id, key, label, kind, mockup_storage_key, print_area)
		 VALUES (?, ?, ?, ?, 'photo', 'Photo', 'image', 'tenants/t/mockup.png', '{"x":10,"y":10,"w":50,"h":50}')`,
		uuid.New(), tenantID, storeID, productID).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO store_branding (tenant_id, store_id, watermark_enabled, watermark_mark,
		   watermark_placement, watermark_opacity, watermark_size)
		 VALUES (?, ?, true, 'name', 'centre', 35, 'medium')`, tenantID, storeID).Error)

	r := gin.New()
	storefront.RegisterStorefront(r.Group("/api/v1"), storefront.Deps{
		Handler: storefront.NewStorefrontHandler(product.NewRepository(db), category.NewRepository(db),
			stores.NewRepository(db), wmQuiet).WithWatermarks(db).WithMediaBaseURL(base),
		SlugCache: stores.NewSlugCache(stores.NewRepository(db), fakeStoresClient{}, &singleflight.Group{}, 5*time.Minute),
	})
	internalsvc.NewWatermarkSourceHandler(db, base).Register(r.Group("/internal"), "")

	w := request(t, r, http.MethodGet, "/api/v1/storefront/stores/wm-seam/products/seam-mug", nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body struct {
		Media           []struct{ URL string } `json:"media"`
		Personalisation []struct {
			MockupURL string `json:"mockup_url"`
		} `json:"personalisation"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Media, 1)
	require.Len(t, body.Personalisation, 1)

	for _, emitted := range []string{body.Media[0].URL, body.Personalisation[0].MockupURL} {
		m := seamRoute.FindStringSubmatch(emitted)
		require.NotNil(t, m, "not a route address: %q", emitted)
		kind, id, version := m[1], m[2], m[3]

		src := httptest.NewRecorder()
		r.ServeHTTP(src, httptest.NewRequest(http.MethodGet, "/internal/watermark-source/wm-seam/"+kind+"/"+id, nil))
		require.Equal(t, http.StatusOK, src.Code, src.Body.String())
		var got internalsvc.WatermarkSourceResponse
		require.NoError(t, json.Unmarshal(src.Body.Bytes(), &got))
		require.Equal(t, version, got.Version, "%s: emitted version must match watermark-source", kind)
	}
}
