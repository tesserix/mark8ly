//go:build integration

package campaignbudget_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/campaignbudget"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// F65: the budget row was only seeded by the 1st-of-month cron, so a store
// that signed up later had none and its first campaign paused with 0 sent.
func TestReserveOrSeed_NewStoreGetsTodaysAllowance(t *testing.T) {
	db := testdb.NewDB(t, "campaign_email_budget", "store_subscriptions")
	ctx := context.Background()
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	require.NoError(t, db.Exec(`INSERT INTO store_subscriptions (tenant_id, store_id, stripe_customer_id, plan, status)
		VALUES ($1, $2, $3, 'trial', 'trialing')`, tenantID, storeID, "cus_"+storeID.String()).Error)

	_, err := campaignbudget.Reserve(ctx, db, storeID, 1)
	require.ErrorIs(t, err, campaignbudget.ErrNoBudgetRow, "precondition: no row yet")

	remaining, err := campaignbudget.ReserveOrSeed(ctx, db, storeID, 1)
	require.NoError(t, err)
	require.Equal(t, 499, remaining, "trial seeds at the D1-3 tier of 500")
}

func TestReserveOrSeed_InactiveStoreStillRefused(t *testing.T) {
	db := testdb.NewDB(t, "campaign_email_budget", "store_subscriptions")
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	require.NoError(t, db.Exec(`INSERT INTO store_subscriptions (tenant_id, store_id, stripe_customer_id, plan, status)
		VALUES ($1, $2, $3, 'starter', 'expired')`, tenantID, storeID, "cus_"+storeID.String()).Error)

	_, err := campaignbudget.ReserveOrSeed(context.Background(), db, storeID, 1)
	require.ErrorIs(t, err, campaignbudget.ErrNoBudgetRow)
}
