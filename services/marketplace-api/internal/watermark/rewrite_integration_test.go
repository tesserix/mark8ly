//go:build integration

package watermark_test

import (
	"context"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/branding"
	"github.com/mark8ly/marketplace-api/internal/watermark"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// seedMedia creates a store with one product and one image, returning the
// store id, media id and the media's original url.
func seedMedia(t *testing.T, db *gorm.DB) (storeID, mediaID, url string) {
	t.Helper()
	tenant, store := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenant, store)
	productID := uuid.NewString()
	require.NoError(t, db.Exec(
		`INSERT INTO products (id, tenant_id, store_id, handle, title, vendor_id) VALUES (?, ?, ?, ?, 'Mug', ?)`,
		productID, tenant, store, "mug-"+productID[:8], testdb.SeedVendor(t, db, tenant)).Error)
	mediaID = uuid.NewString()
	url = "https://storage.googleapis.com/b/" + mediaID + ".jpg"
	require.NoError(t, db.Exec(
		`INSERT INTO product_media (id, product_id, url, storage_key, gcs_path_original, media_type) VALUES (?, ?, ?, ?, '', 'image')`,
		mediaID, productID, url, "t/"+mediaID+".jpg").Error)
	return store.String(), mediaID, url
}

func ptr(s string) *string { return &s }

func TestOriginalsForRoutesRestoresOwnStoresMedia(t *testing.T) {
	db := testdb.NewTx(t)
	store, mediaID, url := seedMedia(t, db)
	other := "https://example.com/x.jpg"

	urls := []*string{ptr(watermark.RoutePath(watermark.KindProduct, mediaID, "0123456789ab")), ptr(other), nil}
	require.NoError(t, watermark.OriginalsForRoutes(context.Background(), db, store, urls))
	require.Equal(t, url, *urls[0])
	require.Equal(t, other, *urls[1])
	require.Nil(t, urls[2])
}

func TestOriginalsForRoutesIgnoresOtherStoresMedia(t *testing.T) {
	db := testdb.NewTx(t)
	storeA, _, _ := seedMedia(t, db)
	_, mediaB, _ := seedMedia(t, db)

	urls := []*string{ptr(watermark.RoutePath(watermark.KindProduct, mediaB, "0123456789ab"))}
	require.NoError(t, watermark.OriginalsForRoutes(context.Background(), db, storeA, urls))
	require.Nil(t, urls[0])
}

func TestOriginalsForRoutesNullsMockupRoutes(t *testing.T) {
	db := testdb.NewTx(t)
	store, mediaID, _ := seedMedia(t, db)

	// Even an id that names a real product media row: a mockup route is never stored.
	urls := []*string{ptr(watermark.RoutePath(watermark.KindMockup, mediaID, "0123456789ab"))}
	require.NoError(t, watermark.OriginalsForRoutes(context.Background(), db, store, urls))
	require.Nil(t, urls[0])
}

func TestRewriteOriginalsWatermarkedStore(t *testing.T) {
	db := testdb.NewTx(t)
	store, mediaID, url := seedMedia(t, db)
	p := watermark.NewPolicy(&branding.StoreBranding{
		WatermarkMark: "name", WatermarkPlacement: "centre", WatermarkSize: "medium", WatermarkOpacity: 30,
	}, "Sugarcoat")

	urls := []*string{ptr(url), ptr("unmatched")}
	require.NoError(t, watermark.RewriteOriginals(context.Background(), db, p, store, urls))
	require.Regexp(t, regexp.MustCompile(`^/media/p/`+mediaID+`/[0-9a-f]{12}$`), *urls[0])
	require.Nil(t, urls[1])

	off := []*string{ptr(url), ptr("unmatched")}
	require.NoError(t, watermark.RewriteOriginals(context.Background(), db, nil, store, off))
	require.Equal(t, url, *off[0])
	require.Equal(t, "unmatched", *off[1])
}
