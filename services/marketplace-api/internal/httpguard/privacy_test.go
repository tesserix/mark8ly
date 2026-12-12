package httpguard

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

func TestTrustedViewerIdentityRequiresTrustedProxy(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.1/32")
	t.Setenv("TRUSTED_VIEWER_IP_HEADER", "true")
	r := gin.New()
	if err := ConfigureProxies(r); err != nil {
		t.Fatal(err)
	}
	r.GET("/", func(c *gin.Context) { c.String(200, c.ClientIP()) })
	for _, tc := range []struct{ peer, want string }{{"127.0.0.1:9000", "203.0.113.10"}, {"198.51.100.1:9000", "198.51.100.1"}} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = tc.peer
		req.Header.Set("X-Mark8ly-Viewer-IP", "203.0.113.10")
		req.Header.Set("X-Forwarded-For", "198.51.100.44")
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		if res.Body.String() != tc.want {
			t.Fatalf("peer=%s got=%s want=%s", tc.peer, res.Body.String(), tc.want)
		}
	}
}
