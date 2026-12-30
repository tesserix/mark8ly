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

func TestUpdateCustomerEmail(t *testing.T) {
	var path string
	seen := url.Values{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		seen, _ = url.ParseQuery(string(b))
		_, _ = w.Write([]byte(`{"id":"cus_1","email":"new@example.com"}`))
	}))
	defer srv.Close()
	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)

	require.NoError(t, billingstripe.UpdateCustomerEmail(context.Background(), c, "cus_1", "new@example.com"))
	require.Equal(t, "/v1/customers/cus_1", path)
	require.Equal(t, "new@example.com", seen.Get("email"))
	require.Len(t, seen, 1, "only the email may change")
}
