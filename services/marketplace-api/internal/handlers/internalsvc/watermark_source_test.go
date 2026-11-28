//go:build integration

package internalsvc_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/handlers/internalsvc"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/watermark"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

const wmMediaBase = "https://media.example.com"

var wmTables = []string{"product_personalisation_fields", "product_media", "products", "store_branding", "stores"}

func seedWMBranding(t *testing.T, db *gorm.DB, s seedStore, enabled bool, logo *string) {
	t.Helper()
	require.NoError(t, db.Exec(`
		INSERT INTO store_branding (tenant_id, store_id, logo_url, watermark_enabled, watermark_mark,
			watermark_placement, watermark_opacity, watermark_size, watermark_color, watermark_direction)
		VALUES (?, ?, ?, ?, 'logo', 'centre', 40, 'large', 'dark', 'vertical')`, s.tenantID, s.storeID, logo, enabled).Error)
}

func seedWMProduct(t *testing.T, db *gorm.DB, s seedStore) uuid.UUID {
	t.Helper()
	id := uuid.New()
	require.NoError(t, db.Exec(`INSERT INTO products (id, tenant_id, store_id, handle, title, vendor_id)
		VALUES (?, ?, ?, ?, 'P', ?)`, id, s.tenantID, s.storeID, "h-"+id.String(), uuid.New()).Error)
	return id
}

func seedWMMedia(t *testing.T, db *gorm.DB, productID uuid.UUID, storageKey, mediaType string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	require.NoError(t, db.Exec(`INSERT INTO product_media (id, product_id, url, storage_key, gcs_path_original, media_type)
		VALUES (?, ?, 'https://x/u', ?, 'gs://orig/o.jpg', ?)`, id, productID, storageKey, mediaType).Error)
	return id
}

func seedWMMockup(t *testing.T, db *gorm.DB, s seedStore, productID uuid.UUID, key *string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	require.NoError(t, db.Exec(`INSERT INTO product_personalisation_fields
		(id, tenant_id, store_id, product_id, key, label, kind, mockup_storage_key)
		VALUES (?, ?, ?, ?, 'photo', 'Photo', 'image', ?)`, id, s.tenantID, s.storeID, productID, key).Error)
	return id
}

func wmGet(db *gorm.DB, secret, header, path string) *httptest.ResponseRecorder {
	r := gin.New()
	internalsvc.NewWatermarkSourceHandler(db, wmMediaBase).Register(r.Group("/internal"), secret)
	req := httptest.NewRequest(http.MethodGet, "/internal/watermark-source/"+path, nil)
	if header != "" {
		req.Header.Set("X-Internal-Auth", header)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestWatermarkSource200(t *testing.T) {
	db := testdb.NewDB(t, wmTables...)
	s := seedStoreFixture(t, db, "wm-200")
	logo := "https://cdn.example.com/logo.png"
	seedWMBranding(t, db, s, true, &logo)
	mid := seedWMMedia(t, db, seedWMProduct(t, db, s), "orig/key.jpg", "image")

	rec := wmGet(db, "", "", "wm-200/p/"+mid.String())
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))

	st, err := stores.NewRepository(db).GetBySlug(t.Context(), "wm-200")
	require.NoError(t, err)
	pol, err := watermark.LoadPolicy(t.Context(), db, st)
	require.NoError(t, err)
	require.Equal(t, wmMediaBase+"/orig/key.jpg", body["source_url"])
	require.Equal(t, pol.VersionFor("orig/key.jpg"), body["version"])
	require.Equal(t, "centre", body["placement"])
	require.EqualValues(t, 40, body["opacity"])
	require.Equal(t, "large", body["size"])
	require.Equal(t, "dark", body["color"])
	require.Equal(t, "vertical", body["direction"])
	require.Equal(t, "logo", body["mark_kind"])
	require.Equal(t, logo, body["logo_url"])
	require.Equal(t, "Acme Roasters", body["store_name"])
	require.Equal(t, "wm-200", body["store_slug"])
}

func TestWatermarkSourceOtherStoresMedia404(t *testing.T) {
	db := testdb.NewDB(t, wmTables...)
	a := seedStoreFixture(t, db, "wm-a")
	b := seedStoreFixture(t, db, "wm-b")
	seedWMBranding(t, db, a, true, nil)
	seedWMBranding(t, db, b, true, nil)
	mid := seedWMMedia(t, db, seedWMProduct(t, db, b), "k.jpg", "image")
	require.Equal(t, http.StatusNotFound, wmGet(db, "", "", "wm-a/p/"+mid.String()).Code)
}

func TestWatermarkSourceOff404(t *testing.T) {
	db := testdb.NewDB(t, wmTables...)
	s := seedStoreFixture(t, db, "wm-off")
	seedWMBranding(t, db, s, false, nil)
	mid := seedWMMedia(t, db, seedWMProduct(t, db, s), "k.jpg", "image")
	require.Equal(t, http.StatusNotFound, wmGet(db, "", "", "wm-off/p/"+mid.String()).Code)
}

func TestWatermarkSourceRequiresInternalAuth(t *testing.T) {
	db := testdb.NewDB(t)
	require.Equal(t, http.StatusUnauthorized, wmGet(db, "topsecret", "wrong", "x/p/"+uuid.NewString()).Code)
}

func TestWatermarkSourceMockup200(t *testing.T) {
	db := testdb.NewDB(t, wmTables...)
	s := seedStoreFixture(t, db, "wm-mock")
	seedWMBranding(t, db, s, true, nil)
	key := "mock/m.png"
	fid := seedWMMockup(t, db, s, seedWMProduct(t, db, s), &key)

	rec := wmGet(db, "", "", "wm-mock/m/"+fid.String())
	require.Equal(t, http.StatusOK, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, wmMediaBase+"/mock/m.png", body["source_url"])
	st, err := stores.NewRepository(db).GetBySlug(t.Context(), "wm-mock")
	require.NoError(t, err)
	pol, err := watermark.LoadPolicy(t.Context(), db, st)
	require.NoError(t, err)
	require.Equal(t, pol.VersionFor(key), body["version"])
}

func TestWatermarkSourceMockupWithoutKey404(t *testing.T) {
	db := testdb.NewDB(t, wmTables...)
	s := seedStoreFixture(t, db, "wm-mock-nokey")
	seedWMBranding(t, db, s, true, nil)
	fid := seedWMMockup(t, db, s, seedWMProduct(t, db, s), nil)
	require.Equal(t, http.StatusNotFound, wmGet(db, "", "", "wm-mock-nokey/m/"+fid.String()).Code)
}

func TestWatermarkSourceNameFallback(t *testing.T) {
	db := testdb.NewDB(t, wmTables...)
	s := seedStoreFixture(t, db, "wm-name")
	seedWMBranding(t, db, s, true, nil) // mark = logo, no logo uploaded
	mid := seedWMMedia(t, db, seedWMProduct(t, db, s), "k.jpg", "image")

	rec := wmGet(db, "", "", "wm-name/p/"+mid.String())
	require.Equal(t, http.StatusOK, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "name", body["mark_kind"])
	require.NotContains(t, body, "logo_url")
}

func TestWatermarkSourceRejects404(t *testing.T) {
	db := testdb.NewDB(t, wmTables...)
	s := seedStoreFixture(t, db, "wm-rej")
	seedWMBranding(t, db, s, true, nil)
	pid := seedWMProduct(t, db, s)
	video := seedWMMedia(t, db, pid, "v.mp4", "video")
	empty := seedWMMedia(t, db, pid, "", "image")
	for name, path := range map[string]string{
		"unknown slug": "nope/p/" + uuid.NewString(),
		"bad kind":     "wm-rej/x/" + uuid.NewString(),
		"bad id":       "wm-rej/p/not-a-uuid",
		"video":        "wm-rej/p/" + video.String(),
		"empty key":    "wm-rej/p/" + empty.String(),
	} {
		require.Equal(t, http.StatusNotFound, wmGet(db, "", "", path).Code, name)
	}
}

func TestWatermarkSourceInactiveStore404(t *testing.T) {
	for _, status := range []string{"suspended", "archived"} {
		t.Run(status, func(t *testing.T) {
			db := testdb.NewDB(t, wmTables...)
			s := seedStoreFixture(t, db, "wm-"+status)
			seedWMBranding(t, db, s, true, nil)
			mid := seedWMMedia(t, db, seedWMProduct(t, db, s), "k.jpg", "image")
			require.Equal(t, http.StatusOK, wmGet(db, "", "", "wm-"+status+"/p/"+mid.String()).Code)
			require.NoError(t, db.Exec(`UPDATE stores SET status = ? WHERE id = ?`, status, s.storeID).Error)
			require.Equal(t, http.StatusNotFound, wmGet(db, "", "", "wm-"+status+"/p/"+mid.String()).Code)
		})
	}
}

func TestWatermarkSourceOtherStoresMockup404(t *testing.T) {
	db := testdb.NewDB(t, wmTables...)
	a := seedStoreFixture(t, db, "wm-ma")
	b := seedStoreFixture(t, db, "wm-mb")
	seedWMBranding(t, db, a, true, nil)
	seedWMBranding(t, db, b, true, nil)
	key := "mock/b.png"
	fid := seedWMMockup(t, db, b, seedWMProduct(t, db, b), &key)
	require.Equal(t, http.StatusNotFound, wmGet(db, "", "", "wm-ma/m/"+fid.String()).Code)
}
