package vendor

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// The vendor routes create and rename a tenant's self-vendor by a tenant ID
// taken from the URL. Unguarded, any caller that reaches /internal could do
// that for any tenant.
func TestVendorRoutes_RequireInternalSecret(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "test-internal-secret"
	tenant := "/internal/tenants/55555555-5555-5555-5555-555555555555"
	routes := []struct{ method, path string }{
		{http.MethodPost, tenant + "/ensure-self-vendor"},
		{http.MethodGet, tenant + "/self-vendor"},
		{http.MethodPatch, tenant + "/self-vendor"},
		{http.MethodGet, "/internal/vendors/99999999-9999-9999-9999-999999999999"},
	}
	for _, rt := range routes {
		for _, sent := range []string{"", "wrong", secret} {
			// svc is nil: a request that gets past the guard reaches the
			// handler and is caught by Recovery as a 500 (or is rejected by
			// body validation with a 400), so anything but 401 means it passed.
			r := gin.New()
			r.Use(gin.Recovery())
			NewHandler(nil).RegisterRoutes(r.Group("/internal"), secret)
			req := httptest.NewRequest(rt.method, rt.path, bytes.NewBufferString("not json"))
			if sent != "" {
				req.Header.Set("X-Internal-Auth", sent)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if sent == secret {
				require.NotEqual(t, http.StatusUnauthorized, w.Code, "%s %s with the secret", rt.method, rt.path)
			} else {
				require.Equal(t, http.StatusUnauthorized, w.Code, "%s %s with header %q", rt.method, rt.path, sent)
			}
		}
	}
}
