package consolepromo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestClient_SendsNoAuthorizationAndAsksForTheMode(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = w.Write([]byte(`{"mode":"test","codes":[]}`))
	}))
	t.Cleanup(srv.Close)

	if _, err := NewClient(Config{CatalogURL: srv.URL, Mode: "test"}, nil).Fetch(context.Background()); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if a := got.Header.Get("Authorization"); a != "" {
		t.Errorf("Authorization = %q, want none from the client", a)
	}
	if m := got.URL.Query().Get("mode"); m != "test" {
		t.Errorf("mode = %q, want test", m)
	}
}

// The real body platform-api serves, copied verbatim from its handler tests.
func TestClient_DecodesPlatformAPIBody(t *testing.T) {
	raw, err := os.ReadFile("testdata/platform-api-promo-catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(raw)
	}))
	t.Cleanup(srv.Close)

	got, err := NewClient(Config{CatalogURL: srv.URL, Mode: "test"}, nil).Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(got.Codes) == 0 || got.Codes[0].Code != "EXTRA30" {
		t.Fatalf("first code = %+v, want EXTRA30", got.Codes)
	}
}
