package stripe_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
)

func TestCreateCustomer_SendsMetadataAndIdempotencyKey(t *testing.T) {
	var seenKey string
	var seenForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenKey = r.Header.Get("Idempotency-Key")
		b, _ := io.ReadAll(r.Body)
		seenForm, _ = url.ParseQuery(string(b))
		w.Header().Set("Request-Id", "req_test")
		_, _ = w.Write([]byte(`{"id":"cus_x","email":"a@b.com"}`))
	}))
	defer srv.Close()

	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)

	cu, err := billingstripe.CreateCustomer(context.Background(), c, billingstripe.CreateCustomerInput{
		StoreID: "store-1", TenantID: "tenant-1", Email: "a@b.com", Name: "Acme", Country: "US",
	})
	require.NoError(t, err)
	require.Equal(t, "cus_x", cu.ID)
	require.Equal(t, billingstripe.CustomerIdempotencyKey("store-1", "a@b.com", "Acme", "US"), seenKey)
	require.Equal(t, "store-1", seenForm.Get("metadata[store_id]"))
	require.Equal(t, "tenant-1", seenForm.Get("metadata[tenant_id]"))
	require.Equal(t, "US", seenForm.Get("address[country]"))
}

func TestSetDefaultPaymentMethodFromSubscription_CopiesSubscriptionPM(t *testing.T) {
	var updatedPath string
	var updatedForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Request-Id", "req_test")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/subscriptions/sub_test_new":
			_, _ = w.Write([]byte(`{"id":"sub_test_new","object":"subscription","default_payment_method":"pm_test_card"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/customers/cus_test_aaaa":
			updatedPath = r.URL.Path
			b, _ := io.ReadAll(r.Body)
			updatedForm, _ = url.ParseQuery(string(b))
			_, _ = w.Write([]byte(`{"id":"cus_test_aaaa","object":"customer"}`))
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)

	require.NoError(t, billingstripe.SetDefaultPaymentMethodFromSubscription(context.Background(), c, "cus_test_aaaa", "sub_test_new"))
	require.Equal(t, "/v1/customers/cus_test_aaaa", updatedPath)
	require.Equal(t, "pm_test_card", updatedForm.Get("invoice_settings[default_payment_method]"))
}

func TestSetDefaultPaymentMethodFromSubscription_NoPMIsNoOp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Request-Id", "req_test")
		_, _ = w.Write([]byte(`{"id":"sub_test_new","object":"subscription","default_payment_method":null}`))
	}))
	defer srv.Close()

	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)
	require.NoError(t, billingstripe.SetDefaultPaymentMethodFromSubscription(context.Background(), c, "cus_test_aaaa", "sub_test_new"))
}

// A customer created for a different currency must not be the one an earlier
// create returned: Stripe replays the first response for a reused key.
func TestCreateCustomer_CurrencyChangesTheKey(t *testing.T) {
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		_, _ = w.Write([]byte(`{"id":"cus_x"}`))
	}))
	defer srv.Close()
	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)

	for _, cur := range []string{"", "aud", "usd"} {
		_, err := billingstripe.CreateCustomer(context.Background(), c, billingstripe.CreateCustomerInput{
			StoreID: "store-1", Email: "a@b.com", Name: "Acme", Currency: cur,
		})
		require.NoError(t, err)
	}
	require.Equal(t, billingstripe.CustomerIdempotencyKey("store-1", "a@b.com", "Acme", ""), keys[0], "no currency keeps the old key")
	require.NotEqual(t, keys[0], keys[1])
	require.NotEqual(t, keys[1], keys[2])
}

func TestGetCustomerSummary_ReadsCurrencyEmailAndName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/customers/cus_x", r.URL.Path)
		_, _ = w.Write([]byte(`{"id":"cus_x","currency":"usd","email":"a@b.com","name":"Acme"}`))
	}))
	defer srv.Close()
	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)

	got, err := billingstripe.GetCustomerSummary(context.Background(), c, "cus_x")
	require.NoError(t, err)
	require.Equal(t, billingstripe.CustomerSummary{Currency: "usd", Email: "a@b.com", Name: "Acme"}, got)
}
