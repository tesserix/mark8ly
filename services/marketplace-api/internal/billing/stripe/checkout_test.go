package stripe_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
)

func TestCreateCheckoutSession_PassesCurrencyAndIdempotency(t *testing.T) {
	seen := url.Values{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		v, _ := url.ParseQuery(string(b))
		for k, vs := range v {
			seen[k] = vs
		}
		_, _ = w.Write([]byte(`{"id":"cs_x","url":"https://checkout.stripe.com/cs_x"}`))
	}))
	defer srv.Close()

	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)

	sess, err := billingstripe.CreateCheckoutSession(context.Background(), c, billingstripe.CheckoutInput{
		StoreID: "store-1", TenantID: "tenant-1", CustomerID: "cus_1",
		PriceID:  "price_starter_monthly",
		Currency: "AUD", Plan: "starter", Period: "monthly",
		SuccessURL: "https://admin.example/success",
		CancelURL:  "https://admin.example/cancel",
		Now:        time.Unix(1_712_000_000, 0),
	})
	require.NoError(t, err)
	require.Equal(t, "cs_x", sess.ID)
	require.Equal(t, "aud", seen.Get("currency"))
	require.Equal(t, "subscription", seen.Get("mode"))
	require.Equal(t, "price_starter_monthly", seen.Get("line_items[0][price]"))
	require.Equal(t, "1", seen.Get("line_items[0][quantity]"))
	require.Contains(t, sess.IdempotencyKey, "checkout:store-1:starter:monthly:")
	require.Equal(t, "store-1", seen.Get("subscription_data[metadata][store_id]"))
	// invoice.paid reads these to name the plan before checkout completes.
	require.Equal(t, "starter", seen.Get("subscription_data[metadata][mark8ly_plan]"))
	require.Equal(t, "monthly", seen.Get("subscription_data[metadata][mark8ly_period]"))
}

func checkoutForm(t *testing.T, in billingstripe.CheckoutInput) url.Values {
	t.Helper()
	seen := url.Values{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		v, _ := url.ParseQuery(string(b))
		for k, vs := range v {
			seen[k] = vs
		}
		_, _ = w.Write([]byte(`{"id":"cs_x","url":"https://checkout.stripe.com/cs_x"}`))
	}))
	defer srv.Close()
	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)
	in.StoreID, in.TenantID, in.CustomerID = "store-1", "tenant-1", "cus_test_aaaa"
	in.PriceID, in.Currency, in.Plan, in.Period = "price_test_aaaa", "AUD", "starter", "monthly"
	in.SuccessURL, in.CancelURL = "https://admin.example/success", "https://admin.example/cancel"
	in.Now = time.Unix(1_712_000_000, 0)
	_, err := billingstripe.CreateCheckoutSession(context.Background(), c, in)
	require.NoError(t, err)
	return seen
}

func TestCreateCheckoutSession_TrialEndSetsSubscriptionTrialEnd(t *testing.T) {
	seen := checkoutForm(t, billingstripe.CheckoutInput{TrialEnd: 1893456000, KeepStore: true})
	require.Equal(t, "1893456000", seen.Get("subscription_data[trial_end]"))
	require.Equal(t, "always", seen.Get("payment_method_collection"))
	require.Equal(t, "1", seen.Get("metadata[keep_store]"))
}

func TestCreateCheckoutSession_NoTrialEndOmitsIt(t *testing.T) {
	seen := checkoutForm(t, billingstripe.CheckoutInput{})
	_, has := seen["subscription_data[trial_end]"]
	require.False(t, has)
	_, has = seen["metadata[keep_store]"]
	require.False(t, has)
	require.Equal(t, "always", seen.Get("payment_method_collection"))
}
