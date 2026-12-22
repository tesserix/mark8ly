//go:build integration

package storefront

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// F60: the admin promises "Blocking prevents this customer from placing
// future orders". Checkout must refuse the blocked email whether the
// shopper is signed in or checks out as a guest with the same address.
func TestIntegration_CheckoutEmailBlocked(t *testing.T) {
	db := testdb.NewTx(t)
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)

	blocked := uuid.NewString() + "@example.com"
	active := uuid.NewString() + "@example.com"
	require.NoError(t, db.Exec(`INSERT INTO customer_profiles (tenant_id, store_id, email, status, block_reason) VALUES (?, ?, ?, 'blocked', 'test')`, tenantID, storeID, blocked).Error)
	require.NoError(t, db.Exec(`INSERT INTO customer_profiles (tenant_id, store_id, email) VALUES (?, ?, ?)`, tenantID, storeID, active).Error)

	ctx := context.Background()
	require.True(t, checkoutEmailBlocked(ctx, db, storeID, blocked))
	require.True(t, checkoutEmailBlocked(ctx, db, storeID, "  "+upper(blocked)+" "), "case and spaces must not bypass the block")
	require.False(t, checkoutEmailBlocked(ctx, db, storeID, active))
	require.False(t, checkoutEmailBlocked(ctx, db, storeID, "new-guest@example.com"))
	require.False(t, checkoutEmailBlocked(ctx, db, uuid.New(), blocked), "a block is per store")
}

func upper(s string) string {
	b := []byte(s)
	for i, ch := range b {
		if ch >= 'a' && ch <= 'z' {
			b[i] = ch - 32
		}
	}
	return string(b)
}
