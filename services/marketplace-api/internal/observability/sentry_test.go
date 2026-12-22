package observability

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getsentry/sentry-go"
	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/httpguard"
)

func sentryTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpguard.Recovery(slog.New(slog.NewTextHandler(io.Discard, nil))))
	r.Use(SentryGin())
	r.POST("/orders/:id/panic", func(*gin.Context) { panic("charge failed for shopper@example.test") })
	r.POST("/orders/:id/fail", func(c *gin.Context) { c.Status(http.StatusBadGateway) })
	r.GET("/ok", func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func sentryRequest(r http.Handler, method, path string) int {
	req := httptest.NewRequest(method, path, strings.NewReader(`{"email":"shopper@example.test","card":"synthetic-card"}`))
	req.Header.Set("Authorization", "Bearer synthetic-session")
	req.Header.Set("Cookie", "session=synthetic-cookie")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func TestInitSentryWithoutDSNIsANoOp(t *testing.T) {
	t.Cleanup(func() { sentry.CurrentHub().BindClient(nil) })
	sentry.CurrentHub().BindClient(nil)

	on, err := InitSentry("")
	if on || err != nil {
		t.Fatalf("InitSentry(\"\") = %v, %v; want false, nil", on, err)
	}
	if sentry.CurrentHub().Client().IsEnabled() {
		t.Fatal("a client was bound without a DSN")
	}
	r := sentryTestRouter()
	if code := sentryRequest(r, http.MethodPost, "/orders/42/panic"); code != http.StatusInternalServerError {
		t.Errorf("panic answered %d, want 500 from the recovery middleware", code)
	}
	if code := sentryRequest(r, http.MethodGet, "/ok"); code != http.StatusOK {
		t.Errorf("ok answered %d", code)
	}
}

func TestSentryReportsPanicsAnd5xxWithoutPersonalData(t *testing.T) {
	t.Cleanup(func() { sentry.CurrentHub().BindClient(nil) })
	t.Setenv("MARK8LY_RELEASE_SHA", "0123456789abcdef0123456789abcdef01234567")
	transport := &sentry.MockTransport{}
	opts := SentryOptions("https://public@example.invalid/1")
	opts.Transport = transport
	if err := sentry.Init(opts); err != nil {
		t.Fatal(err)
	}

	r := sentryTestRouter()
	if code := sentryRequest(r, http.MethodPost, "/orders/42/panic"); code != http.StatusInternalServerError {
		t.Errorf("panic answered %d, want 500", code)
	}
	sentryRequest(r, http.MethodPost, "/orders/42/fail")
	sentryRequest(r, http.MethodGet, "/ok")

	events := transport.Events()
	if len(events) != 2 {
		t.Fatalf("sent %d events, want the panic and the 502", len(events))
	}
	for _, e := range events {
		raw, _ := json.Marshal(e)
		for _, private := range []string{"shopper@example.test", "synthetic-session", "synthetic-cookie", "synthetic-card", "/orders/42"} {
			if strings.Contains(string(raw), private) {
				t.Errorf("event leaked %q: %s", private, raw)
			}
		}
		if e.Request != nil {
			t.Error("event carries the HTTP request")
		}
		if e.Release != "0123456789abcdef0123456789abcdef01234567" {
			t.Errorf("release = %q, want MARK8LY_RELEASE_SHA", e.Release)
		}
		if e.Tags["route"] != "/orders/:id/panic" && e.Tags["route"] != "/orders/:id/fail" {
			t.Errorf("route tag = %q, want the route template", e.Tags["route"])
		}
	}
	if events[0].Message != "charge failed for [email]" {
		t.Errorf("panic message = %q, want it kept with the email masked", events[0].Message)
	}
	if events[1].Tags["status"] != "502" {
		t.Errorf("status tag = %q, want 502", events[1].Tags["status"])
	}
}

// Whatever a future caller attaches, the request and user never leave the process.
func TestScrubEventDropsRequestAndUser(t *testing.T) {
	e := scrubEvent(&sentry.Event{
		Message:   "refund for shopper@example.test failed",
		Request:   &sentry.Request{Data: `{"card":"synthetic-card"}`, Headers: map[string]string{"Authorization": "Bearer synthetic-session"}},
		User:      sentry.User{Email: "shopper@example.test", IPAddress: "192.0.2.1"},
		Exception: []sentry.Exception{{Value: "lookup shopper@example.test: not found"}},
	}, nil)
	raw, _ := json.Marshal(e)
	for _, private := range []string{"shopper@example.test", "synthetic-session", "synthetic-card", "192.0.2.1"} {
		if strings.Contains(string(raw), private) {
			t.Errorf("scrubbed event still has %q", private)
		}
	}
}
