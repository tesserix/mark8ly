//go:build integration

package domain

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

const testTmpl = "https://{slug}.mark8ly.com"

func seedDomain(t *testing.T, db *gorm.DB, tenantID, storeID uuid.UUID, host, status, ssl, verifiedAt string) {
	t.Helper()
	require.NoError(t, db.Exec(`INSERT INTO custom_domains (tenant_id, store_id, domain, status, ssl_status, verified_at)
		VALUES (?, ?, ?, ?, ?, ?::timestamptz)`, tenantID, storeID, host, status, ssl, verifiedAt).Error)
}

func TestIntegration_StorefrontBaseURL(t *testing.T) {
	ctx := context.Background()
	slugURL := func(db *gorm.DB, storeID uuid.UUID) (string, string) {
		var slug string
		require.NoError(t, db.Raw(`SELECT slug FROM stores WHERE id = ?`, storeID).Row().Scan(&slug))
		return slug, "https://" + slug + ".mark8ly.com"
	}
	cases := []struct {
		name        string
		status, ssl string
		wantCustom  bool
		noDomainRow bool
	}{
		{name: "no domain", noDomainRow: true},
		{name: "pending domain", status: "pending", ssl: "pending"},
		{name: "verifying domain", status: "verifying", ssl: "pending"},
		{name: "active without ssl", status: "active", ssl: "pending"},
		{name: "active with ssl", status: "active", ssl: "active", wantCustom: true},
		{name: "removing domain", status: "removing", ssl: "active"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := testdb.NewTx(t)
			tenantID, storeID := uuid.New(), uuid.New()
			testdb.SeedStore(t, db, tenantID, storeID)
			if !c.noDomainRow {
				seedDomain(t, db, tenantID, storeID, "shop.example.org", c.status, c.ssl, "2026-01-01T00:00:00Z")
			}
			slug, slugBase := slugURL(db, storeID)
			want := slugBase
			if c.wantCustom {
				want = "https://shop.example.org"
			}
			require.Equal(t, want, StorefrontBaseURL(ctx, db, storeID, slug, testTmpl))
		})
	}

	t.Run("other store's domain is ignored", func(t *testing.T) {
		db := testdb.NewTx(t)
		tenantID, storeID, otherID := uuid.New(), uuid.New(), uuid.New()
		testdb.SeedStore(t, db, tenantID, storeID)
		testdb.SeedStore(t, db, tenantID, otherID)
		seedDomain(t, db, tenantID, otherID, "other.example.org", "active", "active", "2026-01-01T00:00:00Z")
		slug, slugBase := slugURL(db, storeID)
		require.Equal(t, slugBase, StorefrontBaseURL(ctx, db, storeID, slug, testTmpl))
	})

	t.Run("most recently verified live domain wins", func(t *testing.T) {
		db := testdb.NewTx(t)
		tenantID, storeID := uuid.New(), uuid.New()
		testdb.SeedStore(t, db, tenantID, storeID)
		seedDomain(t, db, tenantID, storeID, "old.example.org", "active", "active", "2026-01-01T00:00:00Z")
		seedDomain(t, db, tenantID, storeID, "new.example.org", "active", "active", "2026-06-01T00:00:00Z")
		slug, _ := slugURL(db, storeID)
		require.Equal(t, "https://new.example.org", StorefrontBaseURL(ctx, db, storeID, slug, testTmpl))
	})
}
