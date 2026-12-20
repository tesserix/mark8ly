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
	"github.com/mark8ly/marketplace-api/internal/webhookevents"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func seedBilledSub(t *testing.T, db *gorm.DB, customer, stripeSub string, status subscription.SubscriptionStatus) uuid.UUID {
	t.Helper()
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	require.NoError(t, db.Create(&subscription.StoreSubscription{
		TenantID: tenantID, StoreID: storeID, StripeCustomerID: customer,
		StripeSubscriptionID: &stripeSub, Plan: subscription.PlanStarter, Status: status,
	}).Error)
	return storeID
}

func dispatchEvent(t *testing.T, db *gorm.DB, id, typ, object string) {
	t.Helper()
	payload := []byte(`{"id":"` + id + `","type":"` + typ + `","data":{"object":` + object + `}}`)
	require.NoError(t, dispatch.New(nil).Dispatch(context.Background(), db, webhookevents.StripeWebhookEvent{
		EventID: id, EventType: typ, Payload: payload,
	}))
}

func statusOf(t *testing.T, db *gorm.DB, storeID uuid.UUID) subscription.StoreSubscription {
	t.Helper()
	var sub subscription.StoreSubscription
	require.NoError(t, db.Where("store_id=?", storeID).First(&sub).Error)
	return sub
}

// A paid retry must bring a dunning store back to active; otherwise the
// ladder expires a store whose merchant has paid.
func TestDispatch_PaidRetryLeavesDunning(t *testing.T) {
	for _, start := range []subscription.SubscriptionStatus{subscription.StatusTrialing, subscription.StatusActive} {
		t.Run(string(start), func(t *testing.T) {
			db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
			cus, sub := "cus_retry_"+string(start), "sub_retry_"+string(start)
			storeID := seedBilledSub(t, db, cus, sub, start)
			inv := `{"customer":"` + cus + `","parent":{"subscription_details":{"subscription":"` + sub + `"}}`

			dispatchEvent(t, db, "evt_f_"+string(start), "invoice.payment_failed",
				inv+`,"hosted_invoice_url":"https://invoice.stripe.com/i/x"}`)
			require.Equal(t, subscription.StatusPastDue, statusOf(t, db, storeID).Status)

			dispatchEvent(t, db, "evt_p_"+string(start), "invoice.paid", inv+`,"amount_paid":1900}`)
			got := statusOf(t, db, storeID)
			require.Equal(t, subscription.StatusActive, got.Status)
			require.Nil(t, got.HostedInvoiceURL, "the dunning payment link must be cleared")
		})
	}
}

func TestDispatch_PaidInvoiceLeavesPaymentActionRequired(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedBilledSub(t, db, "cus_par_paid", "sub_par_paid", subscription.StatusPaymentActionRequired)
	dispatchEvent(t, db, "evt_par_paid", "invoice.paid",
		`{"customer":"cus_par_paid","amount_paid":1900,"parent":{"subscription_details":{"subscription":"sub_par_paid"}}}`)
	require.Equal(t, subscription.StatusActive, statusOf(t, db, storeID).Status)
}

// A failed one-off add-on invoice (another or no subscription) must not
// start dunning on the plan.
func TestDispatch_PaymentFailedOnOtherInvoiceIgnored(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events")
	storeID := seedBilledSub(t, db, "cus_addon_fail", "sub_plan", subscription.StatusActive)

	dispatchEvent(t, db, "evt_addon_none", "invoice.payment_failed", `{"customer":"cus_addon_fail"}`)
	require.Equal(t, subscription.StatusActive, statusOf(t, db, storeID).Status, "no subscription on the invoice")

	dispatchEvent(t, db, "evt_addon_other", "invoice.payment_failed",
		`{"customer":"cus_addon_fail","parent":{"subscription_details":{"subscription":"sub_addon"}}}`)
	require.Equal(t, subscription.StatusActive, statusOf(t, db, storeID).Status, "another subscription's invoice")

	dispatchEvent(t, db, "evt_plan_legacy", "invoice.payment_failed",
		`{"customer":"cus_addon_fail","subscription":"sub_plan"}`)
	require.Equal(t, subscription.StatusPastDue, statusOf(t, db, storeID).Status, "legacy top-level subscription field still matches")
}
