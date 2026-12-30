package marketplaceapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVendorClient_UpdateBillingEmail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPatch, r.Method)
		require.Equal(t, "/internal/tenants/t1/billing-email", r.URL.Path)
		require.Equal(t, "shared-secret", r.Header.Get("X-Internal-Auth"))
		b, _ := io.ReadAll(r.Body)
		var got map[string]string
		require.NoError(t, json.Unmarshal(b, &got))
		require.Equal(t, "new@example.com", got["email"])
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	require.NoError(t, NewVendorClient(srv.URL, "shared-secret").UpdateBillingEmail(context.Background(), "t1", "new@example.com"))
}

func TestVendorClient_UpdateBillingEmail_BadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	require.Error(t, NewVendorClient(srv.URL).UpdateBillingEmail(context.Background(), "t1", "a@b.co"))
}
