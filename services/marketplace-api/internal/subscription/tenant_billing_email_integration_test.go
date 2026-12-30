//go:build integration

package subscription_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func TestUpdateTenantBillingEmail(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions")
	tenantA, tenantB := uuid.New(), uuid.New()
	storeA1, storeA2, storeB := uuid.New(), uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantA, storeA1)
	testdb.SeedStore(t, db, tenantA, storeA2)
	testdb.SeedStore(t, db, tenantB, storeB)
	old := "old@example.com"
	for _, s := range []struct {
		tenant, store uuid.UUID
		cus           string
	}{{tenantA, storeA1, "cus_a"}, {tenantA, storeA2, "cus_a"}, {tenantB, storeB, "cus_b"}} {
		require.NoError(t, db.Create(&subscription.StoreSubscription{
			TenantID: s.tenant, StoreID: s.store, StripeCustomerID: s.cus, Email: &old,
			Plan: subscription.PlanStudio, Status: subscription.StatusActive,
		}).Error)
	}
	var stripeCalls []string
	update := func(_ context.Context, customerID, email string) error {
		stripeCalls = append(stripeCalls, customerID+"|"+email)
		return nil
	}
	ctx := context.Background()

	require.NoError(t, subscription.UpdateTenantBillingEmail(ctx, db, update, tenantA.String(), "New@Example.com"))

	var a1, b subscription.StoreSubscription
	require.NoError(t, db.Where("store_id = ?", storeA1).First(&a1).Error)
	require.NoError(t, db.Where("store_id = ?", storeB).First(&b).Error)
	require.Equal(t, "new@example.com", *a1.Email)
	require.Equal(t, old, *b.Email, "another tenant's billing email changed")
	require.Equal(t, subscription.PlanStudio, a1.Plan)
	require.Equal(t, subscription.StatusActive, a1.Status)
	require.Equal(t, []string{"cus_a|new@example.com"}, stripeCalls, "one Stripe update per distinct customer")

	// Same email again: still fine (the outbox may redeliver).
	require.NoError(t, subscription.UpdateTenantBillingEmail(ctx, db, update, tenantA.String(), "new@example.com"))

	// No subscription at all is not an error.
	require.NoError(t, subscription.UpdateTenantBillingEmail(ctx, db, update, uuid.NewString(), "x@example.com"))

	// A Stripe failure is returned so the caller retries.
	failing := func(context.Context, string, string) error { return errors.New("stripe down") }
	require.Error(t, subscription.UpdateTenantBillingEmail(ctx, db, failing, tenantA.String(), "new@example.com"))
}
