package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Under IDENTITY_PROVIDER=cognito every public mobile sign-in path answers
// 503 mobile_sign_in_unavailable, and nothing else of the mobile group mounts.
func TestRegisterAdminMobile_SignInUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	RegisterAdminMobile(r.Group("/api/v1"), MobileDeps{SignInUnavailable: true})

	for _, p := range []string{"login", "otp/verify", "totp/verify", "otp/resend", "idp/start", "idp/finish"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/mobile/admin/auth/"+p, nil))
		require.Equal(t, http.StatusServiceUnavailable, w.Code, p)
		require.JSONEq(t, `{"error":"mobile_sign_in_unavailable"}`, w.Body.String(), p)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/mobile/admin/stores", nil))
	require.Equal(t, http.StatusNotFound, w.Code)
}
