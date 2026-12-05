package session

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequireInternalAuthForUserHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", RequireInternalAuthForUserHeader("s3cret"), func(c *gin.Context) { c.Status(http.StatusOK) })

	for _, tc := range []struct {
		name         string
		user, secret string
		want         int
	}{
		{"cookie caller, no user header", "", "", http.StatusOK},
		{"user header without the secret", "victim", "", http.StatusUnauthorized},
		{"user header with a wrong secret", "victim", "nope", http.StatusUnauthorized},
		{"user header from the account proxy", "u-1", "s3cret", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			if tc.user != "" {
				req.Header.Set("X-User-Id", tc.user)
			}
			if tc.secret != "" {
				req.Header.Set("X-Internal-Auth", tc.secret)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
		})
	}
}
