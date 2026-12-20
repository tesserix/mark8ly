//go:build integration

package subscription_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// namingStripe records the name the customer was created with.
type namingStripe struct {
	recordingStripe
	name string
}

func (s *namingStripe) CreateCustomer(_ context.Context, _, name string) (string, error) {
	s.name = name
	return "cus_test", nil
}

// #1436: callers that pass no name (change-plan, keep-store, trial, portal)
// got a customer named after the store UUID, which Stripe prints under
// "Bill to" on every invoice. The store's own name is looked up instead.
func TestEnsureStripeCustomer_NamesTheCustomerAfterTheStore(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")
	ctx := context.Background()
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)

	repo := subscription.NewRepository()
	row := &subscription.StoreSubscription{
		ID: uuid.New(), TenantID: tenantID, StoreID: storeID,
		Status: subscription.StatusTrialing, Plan: subscription.PlanTrial,
		SubscriptionPeriod: subscription.PeriodMonthly, PriceTier: subscription.PriceTierDeveloped,
	}
	if err := repo.Create(ctx, db, row); err != nil {
		t.Fatalf("seed subscription: %v", err)
	}

	stripe := &namingStripe{}
	svc := subscription.NewService(subscription.ServiceConfig{DB: db, Repo: repo, Stripe: stripe})
	if _, err := svc.EnsureStripeCustomer(ctx, tenantID, storeID, "owner@example.test", ""); err != nil {
		t.Fatalf("EnsureStripeCustomer: %v", err)
	}
	if stripe.name != "Test Store" {
		t.Errorf("customer name = %q, want the store name %q", stripe.name, "Test Store")
	}
}

func TestSetStripeCustomer_ReplacesOnlyThisStoresCustomer(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")
	ctx := context.Background()
	repo := subscription.NewRepository()
	seed := func() (uuid.UUID, uuid.UUID) {
		tenantID, storeID := uuid.New(), uuid.New()
		testdb.SeedStore(t, db, tenantID, storeID)
		if err := repo.Create(ctx, db, &subscription.StoreSubscription{
			ID: uuid.New(), TenantID: tenantID, StoreID: storeID, StripeCustomerID: "cus_old",
			Status: subscription.StatusTrialing, Plan: subscription.PlanTrial,
			SubscriptionPeriod: subscription.PeriodMonthly, PriceTier: subscription.PriceTierDeveloped,
		}); err != nil {
			t.Fatalf("seed subscription: %v", err)
		}
		return tenantID, storeID
	}
	tenantID, storeID := seed()
	otherTenant, otherStore := seed()

	svc := subscription.NewService(subscription.ServiceConfig{DB: db, Repo: repo, Stripe: &recordingStripe{}})
	got, err := svc.SetStripeCustomer(ctx, tenantID, storeID, "cus_new")
	if err != nil {
		t.Fatalf("SetStripeCustomer: %v", err)
	}
	if got.StripeCustomerID != "cus_new" {
		t.Errorf("returned customer = %q", got.StripeCustomerID)
	}
	saved, _ := repo.GetByStoreID(ctx, db, tenantID, storeID)
	other, _ := repo.GetByStoreID(ctx, db, otherTenant, otherStore)
	if saved.StripeCustomerID != "cus_new" || other.StripeCustomerID != "cus_old" {
		t.Errorf("saved = %q, other store = %q", saved.StripeCustomerID, other.StripeCustomerID)
	}
	if _, err := svc.SetStripeCustomer(ctx, tenantID, storeID, ""); err == nil {
		t.Error("an empty customer id must be refused")
	}
}
