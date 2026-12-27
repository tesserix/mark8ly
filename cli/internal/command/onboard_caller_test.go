package command

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHTTPCallerRetriesRateLimit(t *testing.T) {
	old := retryDelay
	retryDelay = func(int) time.Duration { return 0 }
	defer func() { retryDelay = old }()
	var seen atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":"w1"}}`))
	}))
	defer srv.Close()
	hc := &httpCaller{c: newClient(srv.URL, "t"), s: session{Store: store{ID: "S"}}, base: "/api/cli/stores/S/"}
	if _, err := hc.Call(context.Background(), "POST", "warehouses", map[string]string{"name": "Main"}); err != nil {
		t.Fatalf("Call: %v", err)
	}
	if n := seen.Load(); n != 2 {
		t.Errorf("requests = %d, want 2", n)
	}
}
