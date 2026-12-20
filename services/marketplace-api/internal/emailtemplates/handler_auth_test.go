package emailtemplates

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// test-send mails an arbitrary recipient from the platform's sender; refresh
// evicts the template cache. Neither may be reachable without the secret.
func TestTemplateRoutes_RequireInternalSecret(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "test-internal-secret"
	for _, path := range []string{"/internal/templates/refresh", "/internal/templates/welcome/test"} {
		for _, sent := range []string{"", "wrong", secret} {
			sender := &captureSender{}
			r := gin.New()
			NewHandler(NewLoader(nil), sender).Register(r.Group("/internal"), secret)
			req := httptest.NewRequest(http.MethodPost, path, nil)
			if sent != "" {
				req.Header.Set("X-Internal-Auth", sent)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if sent == secret {
				require.NotEqual(t, http.StatusUnauthorized, w.Code, "%s with the secret", path)
			} else {
				require.Equal(t, http.StatusUnauthorized, w.Code, "%s with header %q", path, sent)
				require.Empty(t, sender.out, "%s must not send when rejected", path)
			}
		}
	}

	// The refresh route answers 200 once the secret is presented.
	r := gin.New()
	NewHandler(NewLoader(nil), &captureSender{}).Register(r.Group("/internal"), secret)
	req := httptest.NewRequest(http.MethodPost, "/internal/templates/refresh", nil)
	req.Header.Set("X-Internal-Auth", secret)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}
