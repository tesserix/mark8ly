package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func assistedRouter(tenantID string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("tenant_id", tenantID); c.Next() })
	r.POST("/submit", AssistedSubmitPerTenant(), func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func TestAssistedSubmitPerTenant_BlocksAfterTheBurstAndIsolatesTenants(t *testing.T) {
	a, b := assistedRouter("assist-tenant-a"), assistedRouter("assist-tenant-b")
	hit := func(r *gin.Engine) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/submit", nil)
		req.RemoteAddr = "1.2.3.4:1"
		r.ServeHTTP(w, req)
		return w.Code
	}
	for i := 0; i < 3; i++ {
		if got := hit(a); got != http.StatusOK {
			t.Fatalf("request %d within the burst: got %d", i+1, got)
		}
	}
	if got := hit(a); got != http.StatusTooManyRequests {
		t.Fatalf("fourth submit must be limited, got %d", got)
	}
	if got := hit(b); got != http.StatusOK {
		t.Fatalf("another tenant must be unaffected, got %d", got)
	}
}
