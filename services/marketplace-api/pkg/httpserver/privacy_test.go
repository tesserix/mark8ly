package httpserver

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/mode"
)

func TestEnginesLogRouteTemplatesAndRecoverWithoutRequestDump(t *testing.T) {
	for _, name := range []string{"admin", "storefront", "merged"} {
		t.Run(name, func(t *testing.T) {
			var logs, recovery bytes.Buffer
			old := gin.DefaultErrorWriter
			gin.DefaultErrorWriter = &recovery
			t.Cleanup(func() { gin.DefaultErrorWriter = old })
			log := slog.New(slog.NewJSONHandler(&logs, nil))
			var r *gin.Engine
			switch name {
			case "admin":
				r = New("test", mode.Admin, log).Admin
			case "storefront":
				r = New("test", mode.Storefront, log).Storefront
			default:
				r = MergedForBoth("test", log)
			}
			r.GET("/people/:email", func(c *gin.Context) { c.Status(200) })
			r.GET("/panic", func(c *gin.Context) { panic("private-panic-detail") })
			for _, target := range []string{"/people/alice@example.test?token=private-query", "/unknown/alice@example.test", "/panic?token=private-query"} {
				req := httptest.NewRequest(http.MethodGet, target, nil)
				req.Header.Set("Cookie", "private-cookie")
				req.Header.Set("X-Internal-Auth", "private-internal-auth")
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				if strings.HasPrefix(target, "/panic") && rec.Code != 500 {
					t.Fatalf("panic status=%d", rec.Code)
				}
			}
			got := logs.String() + recovery.String()
			for _, secret := range []string{"alice@example.test", "private-query", "private-cookie", "private-internal-auth", "private-panic-detail"} {
				if strings.Contains(got, secret) {
					t.Error("HTTP logs leaked sensitive fixture")
				}
			}
			if !strings.Contains(logs.String(), "/people/:email") {
				t.Error("route template missing")
			}
			if recovery.Len() != 0 {
				t.Error("recovery bypasses structured logging")
			}
		})
	}
}

func TestEngineDoesNotTrustArbitraryForwardedHeaders(t *testing.T) {
	r := MergedForBoth("test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.GET("/ip", func(c *gin.Context) { c.String(200, c.ClientIP()) })
	req := httptest.NewRequest("GET", "/ip", nil)
	req.RemoteAddr = "198.51.100.1:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Body.String() != "198.51.100.1" {
		t.Error("untrusted forwarded header controls identity")
	}
}

func TestHTTPDiagnosticsBoundUnknownMethods(t *testing.T) {
	var logs bytes.Buffer
	r := MergedForBoth("test", slog.New(slog.NewJSONHandler(&logs, nil)))
	r.Handle("PRIVATEPERSON", "/method", func(c *gin.Context) { c.Status(200) })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("PRIVATEPERSON", "/method", nil))
	if rec.Code != 200 {
		t.Fatal("request behavior changed")
	}
	if strings.Contains(logs.String(), "PRIVATEPERSON") {
		t.Error("attacker-controlled method reached diagnostics")
	}
}
