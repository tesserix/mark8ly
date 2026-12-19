package admin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/subscription"
)

type fakePrices struct {
	calls   atomic.Int32
	monthly int64
	annual  int64
	err     error
}

func (f *fakePrices) StudioPrices(_ context.Context, _ subscription.PriceTier, _ string) (int64, int64, error) {
	f.calls.Add(1)
	return f.monthly, f.annual, f.err
}

func aud() *string { s := "AUD"; return &s }

func TestEnrichKeepStorePrices_Populated(t *testing.T) {
	f := &fakePrices{monthly: 2900, annual: 29000}
	h := (&SubscriptionHandler{}).WithKeepStorePrices(f)
	resp := SubscriptionResponse{}
	h.enrichKeepStorePrices(context.Background(), &resp, subscription.StoreSubscription{BillingCurrency: aud(), PriceTier: subscription.PriceTierDeveloped})
	require.NotNil(t, resp.KeepStorePrices)
	assert.Equal(t, KeepStorePrices{Currency: "aud", MonthlyMinor: 2900, AnnualMinor: 29000}, *resp.KeepStorePrices)
}

func TestEnrichKeepStorePrices_OmittedWithoutCurrencyOrOnError(t *testing.T) {
	empty := ""
	for name, c := range map[string]*string{"nil": nil, "empty": &empty} {
		f := &fakePrices{monthly: 1, annual: 2}
		resp := SubscriptionResponse{}
		(&SubscriptionHandler{}).WithKeepStorePrices(f).enrichKeepStorePrices(context.Background(), &resp, subscription.StoreSubscription{BillingCurrency: c})
		assert.Nil(t, resp.KeepStorePrices, name)
		assert.EqualValues(t, 0, f.calls.Load(), name)
	}
	f := &fakePrices{err: errors.New("stripe down")}
	resp := SubscriptionResponse{}
	(&SubscriptionHandler{}).WithKeepStorePrices(f).enrichKeepStorePrices(context.Background(), &resp, subscription.StoreSubscription{BillingCurrency: aud()})
	assert.Nil(t, resp.KeepStorePrices)

	// No lookup wired at all.
	resp = SubscriptionResponse{}
	(&SubscriptionHandler{}).enrichKeepStorePrices(context.Background(), &resp, subscription.StoreSubscription{BillingCurrency: aud()})
	assert.Nil(t, resp.KeepStorePrices)
}

func TestCachedPrices_CachesSuccessNotErrorsAndExpires(t *testing.T) {
	now := time.Now()
	f := &fakePrices{monthly: 1, annual: 2}
	c := newCachedPrices(f)
	c.now = func() time.Time { return now }
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		_, _, err := c.StudioPrices(ctx, subscription.PriceTierDeveloped, "aud")
		require.NoError(t, err)
	}
	assert.EqualValues(t, 1, f.calls.Load())
	_, _, _ = c.StudioPrices(ctx, subscription.PriceTierPPP, "aud")
	assert.EqualValues(t, 2, f.calls.Load(), "keyed by tier")

	now = now.Add(11 * time.Minute)
	_, _, _ = c.StudioPrices(ctx, subscription.PriceTierDeveloped, "aud")
	assert.EqualValues(t, 3, f.calls.Load(), "expired after TTL")

	f.err = errors.New("boom")
	for i := 0; i < 2; i++ {
		_, _, err := c.StudioPrices(ctx, subscription.PriceTierDeveloped, "usd")
		require.Error(t, err)
	}
	assert.EqualValues(t, 5, f.calls.Load(), "errors not cached")
}

func TestToSubscriptionResponse_CarriesSubscriptionPeriod(t *testing.T) {
	resp := toSubscriptionResponse(subscription.StoreSubscription{
		Plan: subscription.PlanStarter, Status: subscription.StatusActive,
		SubscriptionPeriod: subscription.PeriodAnnual,
	})
	assert.Equal(t, "annual", resp.SubscriptionPeriod)
}

// Keep-store shows and charges the public plan, id starter (sold as "Studio"),
// never the hand-set studio tier.
func TestStripeKeepStorePrices_ReadsStarterPrices(t *testing.T) {
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.URL.Query().Get("lookup_keys[0]"))
		_, _ = w.Write([]byte(`{"data":[{"id":"price_test_aaaa","currency":"usd","unit_amount":1900,"currency_options":{"aud":{"unit_amount":2900}}}]}`))
	}))
	defer srv.Close()
	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)

	_, _, err := StripeKeepStorePrices{C: c}.StudioPrices(context.Background(), subscription.PriceTierDeveloped, "aud")
	require.NoError(t, err)
	require.Len(t, keys, 2)
	for _, k := range keys {
		assert.True(t, strings.Contains(k, "starter"), "lookup key %q is not the starter plan", k)
	}
}
