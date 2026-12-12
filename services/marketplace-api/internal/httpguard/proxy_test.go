package httpguard

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

func TestInvalidProxyConfigurationDisablesForwardedIdentity(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.1/32,not-a-network")
	r := gin.New()
	if err := ConfigureProxies(r); err == nil {
		t.Fatal("invalid proxy configuration was accepted")
	}
	r.GET("/", func(c *gin.Context) { c.String(200, c.ClientIP()) })
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.1")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Body.String() != "127.0.0.1" {
		t.Fatal("invalid trust configuration allowed a forged identity")
	}
}
