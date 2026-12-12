package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
)

func TestPerIP_AllowsUnderLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(PerIP(10, 10)) // 10 req/s, burst 10
	r.POST("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	for i := 0; i < 10; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/test", nil)
		req.RemoteAddr = "1.2.3.4:12345"
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, w.Code)
		}
	}
}

func TestPerIP_BlocksOverLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	// Very low limit: 1 req/s, burst 1
	r.Use(PerIP(1, 1))
	r.POST("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// First request should pass.
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/test", nil)
	req.RemoteAddr = "1.2.3.4:12345"
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("first request: expected 200, got %d", w.Code)
	}

	// Second immediate request should be rate-limited.
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/test", nil)
	req2.RemoteAddr = "1.2.3.4:12345"
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: expected 429, got %d", w2.Code)
	}
}

func TestPerIP_DifferentIPsIndependent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(PerIP(1, 1))
	r.POST("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// IP A
	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/test", nil)
	req1.RemoteAddr = "1.1.1.1:12345"
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("ip-a: expected 200, got %d", w1.Code)
	}

	// IP B — should still be allowed
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/test", nil)
	req2.RemoteAddr = "2.2.2.2:12345"
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("ip-b: expected 200, got %d", w2.Code)
	}
}

func TestPerIPCannotBypassLimitWithForwardedHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		t.Fatal(err)
	}
	r.Use(PerIP(0.01, 1))
	r.GET("/", func(c *gin.Context) { c.Status(200) })
	for i, forwarded := range []string{"203.0.113.1", "203.0.113.2"} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "198.51.100.1:1234"
		req.Header.Set("X-Forwarded-For", forwarded)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		want := 200
		if i == 1 {
			want = 429
		}
		if rec.Code != want {
			t.Fatalf("request %d status=%d want %d", i, rec.Code, want)
		}
		if i == 1 && rec.Header().Get("Retry-After") == "" {
			t.Error("missing retry guidance")
		}
	}
}

func TestPerIPHonorsConfiguredTrustedProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := r.SetTrustedProxies([]string{"127.0.0.1/32"}); err != nil {
		t.Fatal(err)
	}
	r.Use(PerIP(0.01, 1))
	r.GET("/", func(c *gin.Context) { c.Status(200) })
	for _, tc := range []struct {
		forwarded string
		want      int
	}{{"203.0.113.1, 198.51.100.1", 200}, {"203.0.113.2, 198.51.100.1", 429}, {"198.51.100.2", 200}} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("X-Forwarded-For", tc.forwarded)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("status=%d want=%d", rec.Code, tc.want)
		}
	}
}

func TestKeyedLimiterBoundsNewIdentitiesWithoutResettingExistingBuckets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(buildKeyedLimiter("test:", 0.01, 1, func(c *gin.Context) string { return c.GetHeader("Identity") }))
	r.GET("/", func(c *gin.Context) { c.Status(200) })
	for i := 0; i <= maxBuckets; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Identity", strconv.Itoa(i))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		want := 200
		if i == maxBuckets {
			want = 429
		}
		if rec.Code != want {
			t.Fatalf("identity %d status=%d want=%d", i, rec.Code, want)
		}
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Identity", "0")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != 429 {
		t.Fatal("capacity pressure reset an exhausted bucket")
	}
}

func TestPromoBucketIsNotEvictedBeforeItsBurstCanRefill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := routerWithTenant("tenant-a")
		codes := postN(t, r, 10)
		if codes[9] != 200 {
			t.Fatal("initial burst rejected")
		}
		time.Sleep(6 * time.Hour)
		codes = postN(t, r, 4)
		if codes[0] != 200 || codes[1] != 200 || codes[2] != 429 || codes[3] != 429 {
			t.Fatalf("premature eviction reset daily allowance: %v", codes)
		}
	})
}

func TestInvalidRateConfigurationFailsClosed(t *testing.T) {
	r := gin.New()
	r.Use(PerIP(0, 1))
	r.GET("/", func(c *gin.Context) { c.Status(200) })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 503 {
		t.Fatal("invalid limiter permitted traffic")
	}
	if NewWindow(0, 1).Allow("identity") {
		t.Fatal("invalid window permitted traffic")
	}
}
