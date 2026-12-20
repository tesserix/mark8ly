package gate_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/billing/gate"
)

func runGuard(g gin.HandlerFunc) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/x", g, func(c *gin.Context) { c.Status(http.StatusOK) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/x", nil))
	return w
}

func resolver(g gate.Gate, ok bool, err error) gate.Resolver {
	return func(*gin.Context) (gate.Gate, bool, error) { return g, ok, err }
}

var teapot = gate.Refusal{Status: http.StatusTeapot, Body: func(*gin.Context, gate.Gate) any { return gin.H{"error": "blocked"} }}

func TestGuard(t *testing.T) {
	open := gate.Gate{Phase: gate.PhaseOK, AcceptsOrders: true}
	closed := gate.Gate{Phase: gate.PhaseReadOnly}
	cases := []struct {
		name   string
		res    gate.Resolver
		exempt func(*gin.Context) bool
		want   int
	}{
		{"open store passes", resolver(open, true, nil), nil, http.StatusOK},
		{"read only store is refused with the configured shape", resolver(closed, true, nil), nil, http.StatusTeapot},
		{"exempt request passes even when read only", resolver(closed, true, nil), func(*gin.Context) bool { return true }, http.StatusOK},
		{"request with no store is left to the handler", resolver(closed, false, nil), nil, http.StatusOK},
		{"lookup failure fails open", resolver(gate.Gate{}, true, errors.New("db down")), nil, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := runGuard(gate.Guard(tc.res, teapot, tc.exempt, nil))
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", w.Code, tc.want, w.Body.String())
			}
		})
	}
}
