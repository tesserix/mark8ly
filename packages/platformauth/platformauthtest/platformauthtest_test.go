package platformauthtest_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/platformauth"
	"github.com/mark8ly/platformauth/platformauthtest"
)

// An Authenticate'd request passes the production middleware as exactly the
// operator and capability it names; a pool's token does not pass another's.
func TestAuthenticateIsAcceptedByRequirePlatformAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	pool := platformauthtest.New()
	r := gin.New()
	g := r.Group(platformauth.MountPrefix, platformauth.RequirePlatformAuth(pool.AuthConfig()))
	echo := func(c *gin.Context) {
		c.String(http.StatusOK, c.GetString(platformauth.CtxOperatorID)+"|"+c.GetString(platformauth.CtxCapability))
	}
	g.POST("/admin/tenants/:id/suspend", echo)
	g.GET("/admin/billing/entitlements", echo)

	serve := func(req *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	newReq := func(method, path string) *http.Request {
		return httptest.NewRequest(method, platformauth.MountPrefix+path, nil)
	}

	rec := serve(pool.Authenticate(newReq(http.MethodPost, "/admin/tenants/t1/suspend"), "op_1", "platform"))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "op_1|platform", rec.Body.String())

	rec = serve(pool.Authenticate(newReq(http.MethodGet, "/admin/billing/entitlements"), "", ""))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, platformauth.MachineOperator+"|", rec.Body.String())

	other := platformauthtest.New()
	rec = serve(other.Authenticate(newReq(http.MethodPost, "/admin/tenants/t1/suspend"), "op_1", "platform"))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}
