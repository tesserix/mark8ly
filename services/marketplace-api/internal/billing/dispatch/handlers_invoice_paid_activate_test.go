//go:build integration

package dispatch_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/billing/dispatch"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/statemachine"
	"github.com/mark8ly/marketplace-api/internal/webhookevents"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func seedInvoicePaidRow(t *testing.T, db *gorm.DB, status subscription.SubscriptionStatus) uuid.UUID {
	t.Helper()
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	subID := "sub_test_aaaa"
	require.NoError(t, db.Create(&subscription.StoreSubscription{
		TenantID:             tenantID,
		StoreID:              storeID,
		StripeCustomerID:     "cus_test_aaaa",
		StripeSubscriptionID: &subID,
		Plan:                 subscription.PlanStarter,
		Status:               status,
	}).Error)
	return storeID
}

func invoicePaidEvent(amountPaid, subID string) webhookevents.StripeWebhookEvent {
	return webhookevents.StripeWebhookEvent{
		EventID: "evt_test_aaaa", EventType: "invoice.paid",
		Payload: []byte(`{"id":"evt_test_aaaa","type":"invoice.paid","data":{"object":{` +
			`"id":"in_test_aaaa","customer":"cus_test_aaaa","subscription":"` + subID + `",` +
			`"amount_paid":` + amountPaid + `,"currency":"aud"}}}`),
	}
}

func sendInvoicePaid(t *testing.T, db *gorm.DB, amountPaid, subID string) {
	t.Helper()
	require.NoError(t, dispatch.New(nil).Dispatch(context.Background(), db, invoicePaidEvent(amountPaid, subID)))
}

func TestInvoicePaid_ZeroAmount_TrialingStaysTrialing(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedInvoicePaidRow(t, db, subscription.StatusTrialing)

	sendInvoicePaid(t, db, "0", "sub_test_aaaa")

	require.Equal(t, subscription.StatusTrialing, reloadByStore(t, db, storeID).Status)
}

func TestInvoicePaid_TrialingBecomesActive(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedInvoicePaidRow(t, db, subscription.StatusTrialing)

	sendInvoicePaid(t, db, "2900", "sub_test_aaaa")

	got := reloadByStore(t, db, storeID)
	require.Equal(t, subscription.StatusActive, got.Status)
	require.NotNil(t, got.FirstChargeAt)
}

func TestInvoicePaid_ExpiredBecomesActive(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedInvoicePaidRow(t, db, subscription.StatusExpired)

	sendInvoicePaid(t, db, "2900", "sub_test_aaaa")

	got := reloadByStore(t, db, storeID)
	require.Equal(t, subscription.StatusActive, got.Status)
	require.False(t, statemachine.IsReadOnly(got.Status))
}

func TestInvoicePaid_StoreClosedBecomesActive(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedInvoicePaidRow(t, db, subscription.StatusStoreClosed)

	sendInvoicePaid(t, db, "2900", "sub_test_aaaa")

	got := reloadByStore(t, db, storeID)
	require.Equal(t, subscription.StatusActive, got.Status)
	require.False(t, statemachine.IsReadOnly(got.Status))
}

func TestInvoicePaid_Replay_IsNoOp(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedInvoicePaidRow(t, db, subscription.StatusTrialing)

	sendInvoicePaid(t, db, "2900", "sub_test_aaaa")
	sendInvoicePaid(t, db, "2900", "sub_test_aaaa")

	require.Equal(t, subscription.StatusActive, reloadByStore(t, db, storeID).Status)
}

func TestInvoicePaid_AddOnInvoice_DoesNotActivate(t *testing.T) {
	for _, subID := range []string{"", "sub_test_bbbb"} {
		t.Run("subscription="+subID, func(t *testing.T) {
			db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
			storeID := seedInvoicePaidRow(t, db, subscription.StatusExpired)

			sendInvoicePaid(t, db, "2900", subID)

			require.Equal(t, subscription.StatusExpired, reloadByStore(t, db, storeID).Status)
		})
	}
}
