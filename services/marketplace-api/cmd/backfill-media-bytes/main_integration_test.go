//go:build integration

package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/media"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

type fakeSizer map[string]int64

func (f fakeSizer) Verify(_ context.Context, key string) (*media.Attrs, error) {
	if n, ok := f[key]; ok {
		return &media.Attrs{StorageKey: key, Size: n}, nil
	}
	return nil, errors.New("not found")
}

func seedMedia(t *testing.T, db *gorm.DB, key string) string {
	t.Helper()
	tenant, store := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenant, store)
	productID := uuid.NewString()
	require.NoError(t, db.Exec(
		`INSERT INTO products (id, tenant_id, store_id, handle, title, vendor_id) VALUES (?, ?, ?, ?, 'Mug', ?)`,
		productID, tenant, store, "mug-"+productID[:8], testdb.SeedVendor(t, db, tenant)).Error)
	id := uuid.NewString()
	require.NoError(t, db.Exec(
		`INSERT INTO product_media (id, product_id, url, storage_key, gcs_path_original, media_type) VALUES (?, ?, ?, ?, '', 'image')`,
		id, productID, "https://example.com/"+key, key).Error)
	return id
}

func bytesOf(t *testing.T, db *gorm.DB, id string) *int64 {
	t.Helper()
	var b *int64
	require.NoError(t, db.Raw(`SELECT bytes FROM product_media WHERE id = ?`, id).Scan(&b).Error)
	return b
}

func TestRun_FillsSizesOnlyWithApply(t *testing.T) {
	db := testdb.NewTx(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	found := seedMedia(t, db, "k/found-"+uuid.NewString())
	gone := seedMedia(t, db, "k/gone-"+uuid.NewString())
	var key string
	require.NoError(t, db.Raw(`SELECT storage_key FROM product_media WHERE id = ?`, found).Scan(&key).Error)
	sizes := fakeSizer{key: 2126}

	stats, err := run(context.Background(), db, sizes, 1, false, log)
	require.NoError(t, err, "the backfill query does not match the schema")
	require.GreaterOrEqual(t, stats.Updated, 1)
	require.Nil(t, bytesOf(t, db, found), "a report-only run wrote a size")

	// Batch of 1 also proves the keyset moves past rows left NULL.
	_, err = run(context.Background(), db, sizes, 1, true, log)
	require.NoError(t, err)
	got := bytesOf(t, db, found)
	require.NotNil(t, got)
	require.EqualValues(t, 2126, *got)
	require.Nil(t, bytesOf(t, db, gone), "a missing object must stay unknown, not 0")
}
