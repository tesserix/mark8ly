package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWithPlatform(t *testing.T) {
	echo := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(name + " " + r.URL.Path))
		})
	}
	h := withPlatform(echo("app"), echo("platform"))
	for path, want := range map[string]string{
		"/platform/api/v1/tenants": "platform /api/v1/tenants",
		"/platform":                "platform ",
		"/platformx":               "app /platformx",
		"/api/v1/platform/stores":  "app /api/v1/platform/stores",
		"/health":                  "app /health",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := rec.Body.String(); got != want {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
	if withPlatform(echo("app"), nil) == nil {
		t.Fatal("nil platform must fall back to app")
	}
}
