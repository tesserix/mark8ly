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
	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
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

// fakeSubGetter answers Stripe subscription reads with a fixed status, or err.
type fakeSubGetter struct {
	status string
	err    error
	calls  []string
}

func (f *fakeSubGetter) GetSubscription(_ context.Context, id string) (*billingstripe.Subscription, error) {
	f.calls = append(f.calls, id)
	if f.err != nil {
		return nil, f.err
	}
	return &billingstripe.Subscription{ID: id, Status: f.status}, nil
}

func seedKeepStoreRow(t *testing.T, db *gorm.DB, customerID string, subID *string) uuid.UUID {
	t.Helper()
	return seedKeepStoreRowStatus(t, db, customerID, subID, subscription.StatusTrialing)
}

func seedKeepStoreRowStatus(t *testing.T, db *gorm.DB, customerID string, subID *string, status subscription.SubscriptionStatus) uuid.UUID {
	t.Helper()
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	require.NoError(t, db.Create(&subscription.StoreSubscription{
		TenantID:             tenantID,
		StoreID:              storeID,
		StripeCustomerID:     customerID,
		StripeSubscriptionID: subID,
		Plan:                 subscription.PlanTrial,
		Status:               status,
	}).Error)
	return storeID
}

func keepStoreEvent(customerID, subID string) webhookevents.StripeWebhookEvent {
	return webhookevents.StripeWebhookEvent{
		EventID: "evt_test_keep", EventType: "checkout.session.completed",
		Payload: []byte(`{"id":"evt_test_keep","type":"checkout.session.completed","data":{"object":{` +
			`"id":"cs_test_keep","customer":"` + customerID + `","mode":"subscription",` +
			`"subscription":"` + subID + `","currency":"aud",` +
			`"payment_status":"no_payment_required",` +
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
	require.Equal(t, subscription.PlanStarter, got.Plan, "keep-store buys the public plan (id starter, sold as Studio)")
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
	require.Contains(t, logs.String(), "event=checkout_subscription_overwrite_refused", "stable key for alerting")
}

// A live existing subscription is still never replaced.
func TestCheckoutCompleted_LiveExistingSubscription_IsNotReplaced(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	old := "sub_test_old"
	storeID := seedKeepStoreRow(t, db, "cus_test_aaaa", &old)

	subs := &fakeSubGetter{status: "active"}
	d := dispatch.New(nil).WithCustomerDefaulterForTest(&fakeDefaulter{}).WithSubscriptionGetterForTest(subs)
	require.NoError(t, d.Dispatch(context.Background(), db, keepStoreEvent("cus_test_aaaa", "sub_test_new")))

	require.Equal(t, "sub_test_old", *reloadByStore(t, db, storeID).StripeSubscriptionID)
	require.Equal(t, []string{"sub_test_old"}, subs.calls)
}

// A dead (canceled) subscription id is replaced by the new keep-store one, so
// a store whose subscription was deleted can reopen.
func TestCheckoutCompleted_ReplacesCanceledSubscription(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	old := "sub_test_old"
	storeID := seedKeepStoreRowStatus(t, db, "cus_test_aaaa", &old, subscription.StatusExpired)

	d := dispatch.New(nil).WithCustomerDefaulterForTest(&fakeDefaulter{}).
		WithSubscriptionGetterForTest(&fakeSubGetter{status: "canceled"})
	require.NoError(t, d.Dispatch(context.Background(), db, keepStoreEvent("cus_test_aaaa", "sub_test_new")))

	got := reloadByStore(t, db, storeID)
	require.Equal(t, "sub_test_new", *got.StripeSubscriptionID)
	require.True(t, got.HasDefaultPaymentMethod)
	require.Equal(t, subscription.PlanStarter, got.Plan)
}

// If the old subscription cannot be read, keep refusing: never orphan a
// subscription that might be live.
func TestCheckoutCompleted_SubscriptionFetchFails_KeepsRefusal(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	old := "sub_test_old"
	storeID := seedKeepStoreRow(t, db, "cus_test_aaaa", &old)

	d := dispatch.New(nil).WithCustomerDefaulterForTest(&fakeDefaulter{}).
		WithSubscriptionGetterForTest(&fakeSubGetter{err: errors.New("stripe is down")})
	require.NoError(t, d.Dispatch(context.Background(), db, keepStoreEvent("cus_test_aaaa", "sub_test_new")))

	require.Equal(t, "sub_test_old", *reloadByStore(t, db, storeID).StripeSubscriptionID)
}

// Reopen race: an expired store is charged at once, and invoice.paid can land
// before checkout.session.completed. The invoice cannot activate a row that
// does not know its subscription yet, so the completion must.
func TestCheckoutCompleted_PaidAfterInvoicePaid_ReopensExpiredStore(t *testing.T) {
	for _, status := range []subscription.SubscriptionStatus{subscription.StatusExpired, subscription.StatusStoreClosed} {
		t.Run(string(status), func(t *testing.T) {
			db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
			storeID := seedKeepStoreRowStatus(t, db, "cus_test_aaaa", nil, status)
			d := dispatch.New(nil).WithCustomerDefaulterForTest(&fakeDefaulter{})

			paid := webhookevents.StripeWebhookEvent{
				EventID: "evt_test_paid", EventType: "invoice.paid",
				Payload: []byte(`{"id":"evt_test_paid","type":"invoice.paid","data":{"object":{` +
					`"customer":"cus_test_aaaa","subscription":"sub_test_new","amount_paid":7500}}}`),
			}
			require.NoError(t, d.Dispatch(context.Background(), db, paid))
			require.Equal(t, status, reloadByStore(t, db, storeID).Status, "invoice.paid alone cannot activate")

			ev := keepStoreEvent("cus_test_aaaa", "sub_test_new")
			ev.Payload = bytes.Replace(ev.Payload, []byte(`"payment_status":"no_payment_required"`), []byte(`"payment_status":"paid"`), 1)
			require.NoError(t, d.Dispatch(context.Background(), db, ev))

			got := reloadByStore(t, db, storeID)
			require.Equal(t, subscription.StatusActive, got.Status)
			require.Equal(t, subscription.PlanStarter, got.Plan)
		})
	}
}

// An unpaid completion (a trial Checkout) leaves an expired row alone.
func TestCheckoutCompleted_UnpaidDoesNotReopen(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedKeepStoreRowStatus(t, db, "cus_test_aaaa", nil, subscription.StatusExpired)
	d := dispatch.New(nil).WithCustomerDefaulterForTest(&fakeDefaulter{})
	require.NoError(t, d.Dispatch(context.Background(), db, keepStoreEvent("cus_test_aaaa", "sub_test_new")))
	require.Equal(t, subscription.StatusExpired, reloadByStore(t, db, storeID).Status)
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
