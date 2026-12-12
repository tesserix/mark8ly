package httpguard

import (
	"github.com/gin-gonic/gin"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBodyLimitRejectsOversizedAndBoundsChunkedBodies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, chunked := range []bool{false, true} {
		r := gin.New()
		r.Use(BodyLimit(16))
		r.POST("/", func(c *gin.Context) {
			body, err := io.ReadAll(c.Request.Body)
			if len(body) > 16 {
				t.Fatal("handler read beyond body budget")
			}
			if err != nil {
				c.Status(400)
				return
			}
			c.Status(200)
		})
		req := httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("x", 17)))
		if chunked {
			req.ContentLength = -1
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		want := 413
		if chunked {
			want = 400
		}
		if rec.Code != want {
			t.Fatalf("chunked=%v status=%d want=%d", chunked, rec.Code, want)
		}
	}
}

func TestBodyLimitPreservesBoundarySizedPayload(t *testing.T) {
	r := gin.New()
	r.Use(BodyLimit(16))
	r.POST("/", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			t.Fatal(err)
		}
		c.String(200, string(body))
	})
	req := httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("x", 16)))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != strings.Repeat("x", 16) {
		t.Fatal("valid body changed")
	}
}
