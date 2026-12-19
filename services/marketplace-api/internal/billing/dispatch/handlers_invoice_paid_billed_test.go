//go:build integration

package dispatch_test

import (
	"context"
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

func seedBilledRow(t *testing.T, plan subscription.SubscriptionPlan, period subscription.SubscriptionPeriod) (*gorm.DB, uuid.UUID) {
	t.Helper()
	db := testdb.NewDB(t, "store_subscriptions", "stripe_webhook_events", "billing_email_sends")
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	addr := "owner@example.com"
	require.NoError(t, db.Create(&subscription.StoreSubscription{
		TenantID: tenantID, StoreID: storeID, StripeCustomerID: "cus_test_bbbb",
		Plan: plan, SubscriptionPeriod: period, Status: subscription.StatusTrialing, Email: &addr,
	}).Error)
	return db, storeID
}

func paidInvoice(eventID, fields string) webhookevents.StripeWebhookEvent {
	return webhookevents.StripeWebhookEvent{
		EventID: eventID, EventType: "invoice.paid",
		Payload: []byte(`{"id":"` + eventID + `","type":"invoice.paid","data":{"object":{` +
			`"customer":"cus_test_bbbb",` + fields + `}}}`),
	}
}

// Stripe sends a $0 invoice the moment a trial subscription is created. That
// is not a payment: no first_charge_at, no "first payment went through" email.
func TestInvoicePaid_ZeroAmount_IsNotAFirstCharge(t *testing.T) {
	db, storeID := seedBilledRow(t, subscription.PlanStarter, subscription.PeriodMonthly)
	client := &captureEmailClient{}
	d := dispatch.New(nil).WithEmail(client).WithDB(db)

	require.NoError(t, d.Dispatch(context.Background(), db, paidInvoice("evt_test_zero", `"amount_paid":0`)))
	got := reloadByStore(t, db, storeID)
	require.Nil(t, got.FirstChargeAt, "a $0 trial invoice is not a charge")
	require.Empty(t, client.sends, "no billed email on a $0 invoice")

	require.NoError(t, d.Dispatch(context.Background(), db, paidInvoice("evt_test_paid", `"amount_paid":7500`)))
	got = reloadByStore(t, db, storeID)
	require.NotNil(t, got.FirstChargeAt)
	require.Len(t, client.sends, 1)
}

// The email names the plan as merchants see it, says "annually", and links
// to Settings -> Billing.
func TestInvoicePaid_TrialBilled_DisplayNamePeriodAndBillingURL(t *testing.T) {
	db, storeID := seedBilledRow(t, subscription.PlanStarter, subscription.PeriodAnnual)
	client := &captureEmailClient{}
	d := dispatch.New(nil).WithEmail(client).WithDB(db).WithAdminURLTemplate("https://{slug}-admin.example.test")

	require.NoError(t, d.Dispatch(context.Background(), db, paidInvoice("evt_test_paid", `"amount_paid":71900`)))
	require.Len(t, client.sends, 1)
	data := client.sends[0].data
	require.Equal(t, "Studio", data["plan"])
	require.Equal(t, "annually", data["period"])
	slug := "tst-" + strings.ReplaceAll(storeID.String(), "-", "")[:20]
	require.Equal(t, "https://"+slug+"-admin.example.test/settings/billing", data["billing_url"])
}

// Reopen race: the charge's invoice.paid can land before
// checkout.session.completed has recorded the plan. The subscription's own
// metadata names it, so the confirmation is not lost.
func TestInvoicePaid_TrialBilled_PlanFromSubscriptionMetadataWhenRowIsTrial(t *testing.T) {
	db, _ := seedBilledRow(t, subscription.PlanTrial, subscription.PeriodMonthly)
	client := &captureEmailClient{}
	d := dispatch.New(nil).WithEmail(client).WithDB(db)

	require.NoError(t, d.Dispatch(context.Background(), db, paidInvoice("evt_test_paid",
		`"amount_paid":71900,"parent":{"type":"subscription_details","subscription_details":{`+
			`"subscription":"sub_test_new","metadata":{"mark8ly_plan":"starter","mark8ly_period":"annual"}}}`)))
	require.Len(t, client.sends, 1)
	require.Equal(t, "Studio", client.sends[0].data["plan"])
	require.Equal(t, "annually", client.sends[0].data["period"])
}
