package tenant

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// updateTenant must not edit a tenant it could not authorise. svc is nil:
// a request that skipped the check would reach svc.Update and panic.
func TestUpdateTenant_WithoutAuthzFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(nil, nil)

	r := gin.New()
	r.PATCH("/tenants/:id", h.updateTenant)

	req := httptest.NewRequest(http.MethodPatch, "/tenants/"+testTenantID,
		strings.NewReader(`{"uid":"someone","name":"Renamed"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
}
