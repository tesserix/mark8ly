//go:build integration

package storefront

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func TestIntegration_RecordMarketingOptIn(t *testing.T) {
	db := testdb.NewTx(t)
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	optIn := func(email string) (bool, int64) {
		var v []bool
		res := db.Raw(`SELECT marketing_opt_in FROM customer_profiles WHERE store_id = ? AND email = ?`, storeID, email).Scan(&v)
		require.NoError(t, res.Error)
		if len(v) == 0 {
			return false, 0
		}
		return v[0], int64(len(v))
	}

	guest := uuid.NewString() + "@example.com"
	recordMarketingOptIn(context.Background(), db, tenantID.String(), storeID.String(), "  "+guest+" ", nil)
	got, n := optIn(guest)
	require.True(t, got, "guest profile created with consent")
	require.EqualValues(t, 1, n)

	member := uuid.NewString() + "@example.com"
	require.NoError(t, db.Exec(`INSERT INTO customer_profiles (tenant_id, store_id, email, marketing_opt_in) VALUES (?, ?, ?, false)`,
		tenantID, storeID, member).Error)
	recordMarketingOptIn(context.Background(), db, tenantID.String(), storeID.String(), member, nil)
	got, n = optIn(member)
	require.True(t, got, "existing profile opts in, no duplicate")
	require.EqualValues(t, 1, n)
}
