package storefront

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/billing/gate"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

type fakeGateSource struct {
	g   gate.Gate
	err error
}

func (f fakeGateSource) Gate(context.Context, uuid.UUID, uuid.UUID) (gate.Gate, error) {
	return f.g, f.err
}

func runOrdersGate(src OrdersGateSource, withStore bool) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/checkout", func(c *gin.Context) {
		if withStore {
			c.Set("store", &stores.Store{ID: uuid.NewString(), TenantID: uuid.NewString()})
		}
	}, RequireOrdersOpen(src, nil), func(c *gin.Context) { c.Status(http.StatusOK) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/checkout", nil))
	return w
}

func TestRequireOrdersOpen(t *testing.T) {
	cases := []struct {
		name  string
		src   fakeGateSource
		store bool
		code  int
	}{
		{"open store passes", fakeGateSource{g: gate.Gate{AcceptsOrders: true}}, true, http.StatusOK},
		{"read only store is refused", fakeGateSource{g: gate.Gate{Phase: gate.PhaseReadOnly}}, true, http.StatusForbidden},
		{"lookup failure fails open", fakeGateSource{err: errors.New("db down")}, true, http.StatusOK},
		{"no resolved store is left to the handler", fakeGateSource{g: gate.Gate{}}, false, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := runOrdersGate(tc.src, tc.store)
			if w.Code != tc.code {
				t.Fatalf("status = %d, want %d (%s)", w.Code, tc.code, w.Body.String())
			}
			if tc.code == http.StatusForbidden && !strings.Contains(w.Body.String(), "store_not_accepting_orders") {
				t.Fatalf("refusal must carry the machine code, got %s", w.Body.String())
			}
		})
	}
}

func TestOrdersStatus(t *testing.T) {
	cases := []struct {
		name  string
		src   OrdersGateSource
		store bool
		want  string
	}{
		{"open store accepts orders", fakeGateSource{g: gate.Gate{AcceptsOrders: true}}, true, `"accepts_orders":true`},
		{"read only store does not", fakeGateSource{g: gate.Gate{Phase: gate.PhaseReadOnly}}, true, `"accepts_orders":false`},
		{"lookup failure reports open", fakeGateSource{err: errors.New("db down")}, true, `"accepts_orders":true`},
		{"no resolved store reports open", fakeGateSource{}, false, `"accepts_orders":true`},
		{"unwired gate reports open", nil, true, `"accepts_orders":true`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			r := gin.New()
			r.GET("/s", func(c *gin.Context) {
				if tc.store {
					c.Set("store", &stores.Store{ID: uuid.NewString(), TenantID: uuid.NewString()})
				}
			}, OrdersStatus(tc.src, nil))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s", nil))
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tc.want) {
				t.Fatalf("got %d %s, want %s", w.Code, w.Body.String(), tc.want)
			}
			if strings.Contains(w.Body.String(), "phase") || strings.Contains(w.Body.String(), "days") {
				t.Fatalf("billing detail must not reach shoppers: %s", w.Body.String())
			}
		})
	}
}
