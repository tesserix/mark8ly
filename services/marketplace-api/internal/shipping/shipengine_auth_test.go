package shipping

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShipEngineAuthenticationFailureNeverReturnsProviderBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"errors":[{"message":"synthetic-private-key","request_id":"internal-id"}]}`))
	}))
	defer server.Close()
	c := NewShipEngineCarrier("synthetic-private-key", "test")
	c.baseURL = server.URL
	_, err := c.CreateShipment(t.Context(), ShipmentRequest{Service: "standard"})
	if !errors.Is(err, ErrCarrierAuthentication) {
		t.Fatalf("expected safe authentication error, got %v", err)
	}
	if strings.Contains(err.Error(), "synthetic-private-key") || strings.Contains(err.Error(), "internal-id") {
		t.Fatal("provider details leaked")
	}
}
