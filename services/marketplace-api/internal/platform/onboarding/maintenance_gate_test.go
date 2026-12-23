package onboarding

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/maintenance"
)

// While onboarding is in maintenance (#1576), starting and completing a
// sign-up answer the maintenance 503; the rest of the wizard does not.
func TestSignupClosedForMaintenance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		method, path string
		gated        bool
	}{
		{"POST", "/api/v1/onboarding/sessions", true},
		{"POST", "/api/v1/onboarding/sessions/s1/complete", true},
		{"GET", "/api/v1/onboarding/sessions/s1", false},
		{"POST", "/api/v1/onboarding/promo/validate", false},
	}
	for _, state := range []maintenance.State{
		{Active: true, Surfaces: []string{maintenance.Onboarding}},
		{},
		{Active: true, Surfaces: []string{maintenance.Admin, maintenance.Storefront}},
	} {
		h := NewHandler(nil, nil)
		h.SignupGate = maintenance.Static(state).Guard(maintenance.Onboarding)
		e := gin.New()
		e.Use(gin.RecoveryWithWriter(io.Discard)) // the nil service panics past the gate
		h.Register(e.Group("/api/v1"))
		for _, tc := range cases {
			w := httptest.NewRecorder()
			e.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"email":"a@example.com","code":"X"}`)))
			refused := w.Code == http.StatusServiceUnavailable && strings.Contains(w.Body.String(), `"error":"maintenance"`)
			if want := tc.gated && state.Blocks(maintenance.Onboarding); refused != want {
				t.Errorf("%+v %s %s: refused = %v, want %v (status %d)", state, tc.method, tc.path, refused, want, w.Code)
			}
		}
	}
}
