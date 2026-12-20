package keepstore_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/keepstore"
)

var (
	tenantID = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	storeID  = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	now      = time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
)

type fakeSubs struct {
	row   subscription.StoreSubscription
	calls *[]string
}

func (f *fakeSubs) GetSubscription(_ context.Context, _, _ uuid.UUID) (*subscription.StoreSubscription, error) {
	*f.calls = append(*f.calls, "get")
	r := f.row
	return &r, nil
}

func (f *fakeSubs) SetStripeCustomer(_ context.Context, _, _ uuid.UUID, customerID string) (*subscription.StoreSubscription, error) {
	*f.calls = append(*f.calls, "set-customer")
	f.row.StripeCustomerID = customerID
	r := f.row
	return &r, nil
}

func (f *fakeSubs) EnsureStripeCustomer(_ context.Context, _, _ uuid.UUID, _, _ string) (*subscription.StoreSubscription, error) {
	*f.calls = append(*f.calls, "ensure")
	if f.row.StripeCustomerID == "" {
		f.row.StripeCustomerID = "cus_test_aaaa"
	}
	r := f.row
	return &r, nil
}

type priceArgs struct {
	plan     subscription.SubscriptionPlan
	period   subscription.SubscriptionPeriod
	currency string
	tier     subscription.PriceTier
}

type fakeStripe struct {
	calls     *[]string
	subStatus string // status GetSubscription reports; "" means "active"
	subErr    error
	price     priceArgs
	checkouts []billingstripe.CheckoutInput
	portals   []billingstripe.PortalInput
	// customerCurrency is the currency Stripe has locked the customer to.
	customerCurrency string
	created          []billingstripe.CreateCustomerInput
}

func (f *fakeStripe) CustomerSummary(_ context.Context, id string) (billingstripe.CustomerSummary, error) {
	*f.calls = append(*f.calls, "customer")
	return billingstripe.CustomerSummary{Currency: f.customerCurrency, Email: "owner@example.test", Name: "Bondi"}, nil
}

func (f *fakeStripe) CreateCustomer(_ context.Context, in billingstripe.CreateCustomerInput) (string, error) {
	*f.calls = append(*f.calls, "create-customer")
	f.created = append(f.created, in)
	return "cus_test_new", nil
}

func (f *fakeStripe) PriceIDFor(_ context.Context, plan subscription.SubscriptionPlan, period subscription.SubscriptionPeriod, currency string, tier subscription.PriceTier) (string, error) {
	*f.calls = append(*f.calls, "price")
	f.price = priceArgs{plan, period, currency, tier}
	return "price_test_aaaa", nil
}

func (f *fakeStripe) CreateCheckoutSession(_ context.Context, in billingstripe.CheckoutInput) (*billingstripe.CheckoutSession, error) {
	*f.calls = append(*f.calls, "checkout")
	f.checkouts = append(f.checkouts, in)
	return &billingstripe.CheckoutSession{URL: "https://checkout.test/aaaa"}, nil
}

func (f *fakeStripe) CreatePortalSession(_ context.Context, in billingstripe.PortalInput) (*billingstripe.PortalSession, error) {
	*f.calls = append(*f.calls, "portal")
	f.portals = append(f.portals, in)
	return &billingstripe.PortalSession{URL: "https://portal.test/aaaa"}, nil
}

func (f *fakeStripe) GetSubscription(_ context.Context, id string) (*billingstripe.Subscription, error) {
	*f.calls = append(*f.calls, "getsub")
	if f.subErr != nil {
		return nil, f.subErr
	}
	status := f.subStatus
	if status == "" {
		status = "active"
	}
	return &billingstripe.Subscription{ID: id, Status: status}, nil
}

func strp(s string) *string { return &s }

// trialRow is a trialing store whose trial ends 30 days after now.
func trialRow() subscription.StoreSubscription {
	ends := now.Add(30 * 24 * time.Hour)
	return subscription.StoreSubscription{
		TenantID:         tenantID,
		StoreID:          storeID,
		StripeCustomerID: "cus_test_aaaa",
		Status:           subscription.StatusTrialing,
		TrialEndsAt:      &ends,
		BillingCurrency:  strp("aud"),
		PriceTier:        subscription.PriceTierDeveloped,
	}
}

func setup(row subscription.StoreSubscription) (*keepstore.Service, *fakeStripe, *[]string) {
	calls := &[]string{}
	st := &fakeStripe{calls: calls}
	return keepstore.New(&fakeSubs{row: row, calls: calls}, st), st, calls
}

func input() keepstore.Input {
	return keepstore.Input{
		TenantID:   tenantID,
		StoreID:    storeID,
		Period:     subscription.PeriodAnnual,
		Email:      "owner@example.test",
		SuccessURL: "https://admin.example.test/settings/billing?keep_store=done",
		CancelURL:  "https://admin.example.test/settings/billing",
		Now:        now,
	}
}

func TestStart_TrialingNoSubscription_OpensCheckoutWithTrialEnd(t *testing.T) {
	row := trialRow()
	svc, st, _ := setup(row)

	out, err := svc.Start(context.Background(), input())
	require.NoError(t, err)

	assert.Equal(t, "checkout", out.Kind)
	assert.Equal(t, "https://checkout.test/aaaa", out.URL)
	require.Len(t, st.checkouts, 1)
	in := st.checkouts[0]
	assert.Equal(t, row.TrialEndsAt.Unix(), in.TrialEnd)
	assert.Equal(t, "price_test_aaaa", in.PriceID)
	assert.True(t, in.KeepStore)
	assert.Equal(t, "cus_test_aaaa", in.CustomerID)
	assert.Equal(t, "aud", in.Currency)
	assert.Equal(t, priceArgs{subscription.PlanStarter, subscription.PeriodAnnual, "aud", subscription.PriceTierDeveloped}, st.price)
	assert.Equal(t, "starter", in.Plan, "the public plan sold as Studio is id starter")
}

func TestStart_TrialEndingWithin48h_ClampsTrialEnd(t *testing.T) {
	row := trialRow()
	ends := now.Add(20 * time.Hour)
	row.TrialEndsAt = &ends
	svc, st, _ := setup(row)

	_, err := svc.Start(context.Background(), input())
	require.NoError(t, err)

	require.Len(t, st.checkouts, 1)
	// Start of the UTC day + 24h + 49h: >= now+49h for any now that day.
	want := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	assert.Equal(t, want.Unix(), st.checkouts[0].TrialEnd)
	assert.GreaterOrEqual(t, st.checkouts[0].TrialEnd, now.Add(49*time.Hour).Unix())
}

// A retry the same UTC day reuses the checkout idempotency key, so it must
// send the same trial_end, including when one call is inside the clamp window
// and the other is not.
func TestStart_ClampIsStableWithinDay(t *testing.T) {
	row := trialRow()
	ends := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) // 50h after 10:00, 28h after 23:59
	row.TrialEndsAt = &ends

	var got []int64
	for _, at := range []time.Time{
		time.Date(2026, 12, 19, 0, 0, 1, 0, time.UTC),
		time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 19, 23, 59, 59, 0, time.UTC),
	} {
		svc, st, _ := setup(row)
		in := input()
		in.Now = at
		_, err := svc.Start(context.Background(), in)
		require.NoError(t, err)
		require.Len(t, st.checkouts, 1)
		te := st.checkouts[0].TrialEnd
		assert.GreaterOrEqual(t, te, at.Add(49*time.Hour).Unix(), "at %s", at)
		assert.GreaterOrEqual(t, te, ends.Unix(), "never before the trial end")
		got = append(got, te)
	}
	assert.Equal(t, got[0], got[1])
	assert.Equal(t, got[0], got[2])
}

func TestStart_TrialEnded_OpensCheckoutWithoutTrialEnd(t *testing.T) {
	row := trialRow()
	row.Status = subscription.StatusExpired
	ended := now.Add(-24 * time.Hour)
	row.TrialEndsAt = &ended
	svc, st, _ := setup(row)

	out, err := svc.Start(context.Background(), input())
	require.NoError(t, err)

	assert.Equal(t, "checkout", out.Kind)
	require.Len(t, st.checkouts, 1)
	assert.Equal(t, int64(0), st.checkouts[0].TrialEnd)
}

func TestStart_ExistingSubscription_ReturnsPortal(t *testing.T) {
	row := trialRow()
	row.StripeSubscriptionID = strp("sub_test_aaaa")
	svc, st, _ := setup(row)

	out, err := svc.Start(context.Background(), input())
	require.NoError(t, err)

	assert.Equal(t, "portal", out.Kind)
	assert.Equal(t, "https://portal.test/aaaa", out.URL)
	assert.Empty(t, st.checkouts)
	require.Len(t, st.portals, 1)
	assert.Equal(t, "cus_test_aaaa", st.portals[0].CustomerID)
}

// A store whose subscription has ended cannot be revived in the portal, so it
// gets a new Checkout instead.
func TestStart_DeadExistingSubscription_OpensCheckout(t *testing.T) {
	for _, status := range []string{"canceled", "incomplete_expired"} {
		row := trialRow()
		row.Status = subscription.StatusExpired
		row.StripeSubscriptionID = strp("sub_test_aaaa")
		svc, st, _ := setup(row)
		st.subStatus = status

		out, err := svc.Start(context.Background(), input())
		require.NoError(t, err, status)
		assert.Equal(t, "checkout", out.Kind, status)
		assert.Empty(t, st.portals, status)
		require.Len(t, st.checkouts, 1, status)
	}
}

func TestStart_LiveExistingSubscription_ReturnsPortal(t *testing.T) {
	for _, status := range []string{"trialing", "active", "past_due", "incomplete", "unpaid"} {
		row := trialRow()
		row.StripeSubscriptionID = strp("sub_test_aaaa")
		svc, st, _ := setup(row)
		st.subStatus = status

		out, err := svc.Start(context.Background(), input())
		require.NoError(t, err, status)
		assert.Equal(t, "portal", out.Kind, status)
		assert.Empty(t, st.checkouts, status)
	}
}

// If Stripe cannot say whether the subscription is live, fail rather than
// risk a second subscription.
func TestStart_SubscriptionReadFails_Errors(t *testing.T) {
	row := trialRow()
	row.StripeSubscriptionID = strp("sub_test_aaaa")
	svc, st, _ := setup(row)
	st.subErr = errors.New("stripe is down")

	_, err := svc.Start(context.Background(), input())
	require.Error(t, err)
	assert.Empty(t, st.checkouts)
	assert.Empty(t, st.portals)
}

func TestStart_EmptyBillingCurrency_Errors(t *testing.T) {
	row := trialRow()
	row.BillingCurrency = nil
	svc, st, _ := setup(row)

	_, err := svc.Start(context.Background(), input())
	assert.True(t, errors.Is(err, keepstore.ErrBillingCurrencyMissing), "got %v", err)
	assert.Empty(t, st.checkouts)
	assert.Empty(t, st.portals)
	assert.Equal(t, priceArgs{}, st.price)
}

func TestStart_Active_NotEligible(t *testing.T) {
	for _, s := range []subscription.SubscriptionStatus{
		subscription.StatusActive, subscription.StatusPastDue, subscription.StatusPaymentActionRequired,
		subscription.StatusPendingHardDelete, subscription.StatusHardDeleted,
	} {
		row := trialRow()
		row.Status = s
		svc, _, calls := setup(row)

		_, err := svc.Start(context.Background(), input())
		assert.True(t, errors.Is(err, keepstore.ErrNotEligible), "%s: got %v", s, err)
		assert.Equal(t, []string{"get"}, *calls, "%s: no customer or Stripe call", s)
	}
}

// A cancel_scheduled row still carries cancel_at_period_end and its old
// period end; a new subscription here would bill while FinalizeCron closes
// the store. The merchant must restore first.
func TestStart_CancelScheduled_RestoreFirst(t *testing.T) {
	row := trialRow()
	row.Status = subscription.StatusCancelScheduled
	svc, _, calls := setup(row)

	_, err := svc.Start(context.Background(), input())
	assert.True(t, errors.Is(err, keepstore.ErrRestoreFirst), "got %v", err)
	assert.Equal(t, []string{"get"}, *calls, "no customer or Stripe call")
}

func TestStart_EnsuresCustomerFirst(t *testing.T) {
	row := trialRow()
	row.StripeCustomerID = ""
	svc, st, calls := setup(row)

	_, err := svc.Start(context.Background(), input())
	require.NoError(t, err)

	assert.Equal(t, []string{"get", "ensure", "customer", "price", "checkout"}, *calls)
	require.Len(t, st.checkouts, 1)
	assert.Equal(t, "cus_test_aaaa", st.checkouts[0].CustomerID)
}

// A customer Stripe has locked to another currency cannot open a checkout in
// the store's currency; a fresh customer in the store's currency is used.
func TestStart_CustomerInAnotherCurrency_GetsAFreshCustomer(t *testing.T) {
	svc, st, calls := setup(trialRow())
	st.customerCurrency = "usd"

	out, err := svc.Start(context.Background(), keepstore.Input{
		TenantID: tenantID, StoreID: storeID, Period: subscription.PeriodMonthly, Now: now,
	})
	require.NoError(t, err)
	require.Equal(t, "checkout", out.Kind)
	require.Len(t, st.created, 1)
	require.Equal(t, "aud", st.created[0].Currency)
	require.Equal(t, storeID.String(), st.created[0].StoreID)
	require.Equal(t, "owner@example.test", st.created[0].Email, "keeps the old customer's details")
	require.Equal(t, "Bondi", st.created[0].Name)
	require.Contains(t, *calls, "set-customer")
	require.Equal(t, "cus_test_new", st.checkouts[0].CustomerID)
}

func TestStart_CustomerWithNoOrTheSameCurrency_IsKept(t *testing.T) {
	for _, cur := range []string{"", "aud", "AUD"} {
		svc, st, calls := setup(trialRow())
		st.customerCurrency = cur
		_, err := svc.Start(context.Background(), keepstore.Input{
			TenantID: tenantID, StoreID: storeID, Period: subscription.PeriodMonthly, Now: now,
		})
		require.NoError(t, err)
		require.Empty(t, st.created, cur)
		require.NotContains(t, *calls, "set-customer")
		require.Equal(t, "cus_test_aaaa", st.checkouts[0].CustomerID)
	}
}
