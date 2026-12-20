package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// These routes re-verify a domain and refresh its certificate for any domain
// ID, with no tenant check. Only the internal secret stands in front of them.
func TestInternalDomainRoutes_RequireInternalSecret(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "test-internal-secret"
	for _, path := range []string{"/internal/domains/not-a-uuid/verify", "/internal/domains/not-a-uuid/refresh-status"} {
		for _, sent := range []string{"", "wrong", secret} {
			r := gin.New()
			NewInternalDomainsHandler(nil, nil, nil).Register(r.Group("/internal"), secret)
			req := httptest.NewRequest(http.MethodPost, path, nil)
			if sent != "" {
				req.Header.Set("X-Internal-Auth", sent)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if sent == secret {
				// Past the guard, the malformed ID is rejected before any lookup.
				require.Equal(t, http.StatusBadRequest, w.Code, "%s with the secret", path)
			} else {
				require.Equal(t, http.StatusUnauthorized, w.Code, "%s with header %q", path, sent)
			}
		}
	}
}
