package analytics

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCaptureSendsIdsAndGroupsOnly(t *testing.T) {
	got := make(chan map[string]any, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/i/v0/e/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got <- body
	}))
	defer srv.Close()

	New("phc_test", srv.URL+"/", "development", nil).Capture("order_placed", "tenant-1", "store-1", map[string]any{"currency": "AUD"})

	select {
	case b := <-got:
		if b["event"] != "order_placed" || b["distinct_id"] != "tenant-1" || b["api_key"] != "phc_test" {
			t.Fatalf("body = %v", b)
		}
		p := b["properties"].(map[string]any)
		g := p["$groups"].(map[string]any)
		if g["tenant"] != "tenant-1" || g["store"] != "store-1" || p["environment"] != "development" || p["currency"] != "AUD" {
			t.Fatalf("properties = %v", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no event sent")
	}
}

func TestNoKeyMeansNoClient(t *testing.T) {
	if New("", "https://eu.i.posthog.com", "", nil) != nil {
		t.Fatal("want nil client without a key")
	}
	var c *Client
	c.Capture("order_placed", "t", "s", nil) // nil-safe
}
