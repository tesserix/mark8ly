//go:build integration

package dispatch_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/billing/dispatch"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/webhookevents"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

type fakeDefaulter struct {
	calls []string
	err   error
}

func (f *fakeDefaulter) SetDefaultPaymentMethodFromSubscription(_ context.Context, customerID, subscriptionID string) error {
	f.calls = append(f.calls, customerID+"|"+subscriptionID)
	return f.err
}

func seedKeepStoreRow(t *testing.T, db *gorm.DB, customerID string, subID *string) uuid.UUID {
	t.Helper()
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	require.NoError(t, db.Create(&subscription.StoreSubscription{
		TenantID:             tenantID,
		StoreID:              storeID,
		StripeCustomerID:     customerID,
		StripeSubscriptionID: subID,
		Plan:                 subscription.PlanStarter,
		Status:               subscription.StatusTrialing,
	}).Error)
	return storeID
}

func keepStoreEvent(customerID, subID string) webhookevents.StripeWebhookEvent {
	return webhookevents.StripeWebhookEvent{
		EventID: "evt_test_keep", EventType: "checkout.session.completed",
		Payload: []byte(`{"id":"evt_test_keep","type":"checkout.session.completed","data":{"object":{` +
			`"id":"cs_test_keep","customer":"` + customerID + `","mode":"subscription",` +
			`"subscription":"` + subID + `","currency":"aud",` +
			`"metadata":{"plan":"starter","period":"monthly","keep_store":"1"}}}}`),
	}
}

func reloadByStore(t *testing.T, db *gorm.DB, storeID uuid.UUID) subscription.StoreSubscription {
	t.Helper()
	var got subscription.StoreSubscription
	require.NoError(t, db.Where("store_id = ?", storeID).First(&got).Error)
	return got
}

func TestCheckoutCompleted_KeepStore_SetsSubscriptionAndCardOnFile(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedKeepStoreRow(t, db, "cus_test_aaaa", nil)

	fake := &fakeDefaulter{}
	d := dispatch.New(nil).WithCustomerDefaulterForTest(fake)
	require.NoError(t, d.Dispatch(context.Background(), db, keepStoreEvent("cus_test_aaaa", "sub_test_new")))

	got := reloadByStore(t, db, storeID)
	require.NotNil(t, got.StripeSubscriptionID)
	require.Equal(t, "sub_test_new", *got.StripeSubscriptionID)
	require.True(t, got.HasDefaultPaymentMethod)
	require.Equal(t, subscription.StatusTrialing, got.Status)
	require.Equal(t, []string{"cus_test_aaaa|sub_test_new"}, fake.calls)
}

func TestCheckoutCompleted_DoesNotOverwriteDifferentSubscription(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	old := "sub_test_old"
	storeID := seedKeepStoreRow(t, db, "cus_test_aaaa", &old)

	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	fake := &fakeDefaulter{}
	d := dispatch.New(nil).WithCustomerDefaulterForTest(fake)
	require.NoError(t, d.Dispatch(context.Background(), db, keepStoreEvent("cus_test_aaaa", "sub_test_new")))

	got := reloadByStore(t, db, storeID)
	require.NotNil(t, got.StripeSubscriptionID)
	require.Equal(t, "sub_test_old", *got.StripeSubscriptionID)
	require.False(t, got.HasDefaultPaymentMethod)
	require.Empty(t, fake.calls)
	require.True(t, strings.Contains(logs.String(), "level=ERROR"), "want an error log, got %q", logs.String())
	require.Contains(t, logs.String(), "sub_test_new")
}

func TestCheckoutCompleted_Replay_IsNoOp(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedKeepStoreRow(t, db, "cus_test_aaaa", nil)

	fake := &fakeDefaulter{}
	d := dispatch.New(nil).WithCustomerDefaulterForTest(fake)
	ev := keepStoreEvent("cus_test_aaaa", "sub_test_new")
	require.NoError(t, d.Dispatch(context.Background(), db, ev))
	first := reloadByStore(t, db, storeID)

	require.NoError(t, d.Dispatch(context.Background(), db, ev))
	second := reloadByStore(t, db, storeID)

	require.Equal(t, *first.StripeSubscriptionID, *second.StripeSubscriptionID)
	require.Equal(t, first.HasDefaultPaymentMethod, second.HasDefaultPaymentMethod)
	require.Equal(t, first.Status, second.Status)
	require.Equal(t, first.BillingCurrency, second.BillingCurrency)
	require.Len(t, fake.calls, 2, "defaulter runs once per delivery")
}

// A defaulter failure must fail the event so the webhook transaction rolls
// back and Stripe redelivers it: customer.updated would otherwise reset
// has_default_payment_method to false with no retry.
func TestCheckoutCompleted_KeepStore_DefaulterErrorIsReturned(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedKeepStoreRow(t, db, "cus_test_aaaa", nil)

	stripeDown := errors.New("stripe is down")
	d := dispatch.New(nil).WithCustomerDefaulterForTest(&fakeDefaulter{err: stripeDown})
	err := db.Transaction(func(tx *gorm.DB) error {
		return d.Dispatch(context.Background(), tx, keepStoreEvent("cus_test_aaaa", "sub_test_new"))
	})
	require.ErrorIs(t, err, stripeDown)

	got := reloadByStore(t, db, storeID)
	require.Nil(t, got.StripeSubscriptionID, "rolled back: subscription id not committed")
	require.False(t, got.HasDefaultPaymentMethod, "rolled back: card-on-file not committed")
}

func TestCheckoutCompleted_KeepStore_RecordsPeriod(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedKeepStoreRow(t, db, "cus_test_aaaa", nil)

	ev := keepStoreEvent("cus_test_aaaa", "sub_test_new")
	ev.Payload = bytes.Replace(ev.Payload, []byte(`"period":"monthly"`), []byte(`"period":"annual"`), 1)
	d := dispatch.New(nil).WithCustomerDefaulterForTest(&fakeDefaulter{})
	require.NoError(t, d.Dispatch(context.Background(), db, ev))

	require.Equal(t, subscription.PeriodAnnual, reloadByStore(t, db, storeID).SubscriptionPeriod)
}
