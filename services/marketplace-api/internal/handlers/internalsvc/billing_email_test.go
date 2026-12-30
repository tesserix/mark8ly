package internalsvc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func billingRouter(fn billingEmailFn) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewBillingEmailHandler(fn).Register(r.Group("/internal"), "secret")
	return r
}

func doBilling(r *gin.Engine, tenant, body, secret string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPatch, "/internal/tenants/"+tenant+"/billing-email", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("X-Internal-Auth", secret)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestBillingEmail_Updates(t *testing.T) {
	var got string
	r := billingRouter(func(_ context.Context, tenantID, email string) error {
		got = tenantID + "|" + email
		return nil
	})
	w := doBilling(r, "11111111-1111-1111-1111-111111111111", `{"email":"new@example.com"}`, "secret")
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Equal(t, "11111111-1111-1111-1111-111111111111|new@example.com", got)
}

func TestBillingEmail_RejectsBadInput(t *testing.T) {
	r := billingRouter(func(context.Context, string, string) error { t.Fatal("called"); return nil })
	require.Equal(t, http.StatusBadRequest, doBilling(r, "11111111-1111-1111-1111-111111111111", `{"email":"nope"}`, "secret").Code)
	require.Equal(t, http.StatusBadRequest, doBilling(r, "not-a-uuid", `{"email":"a@b.co"}`, "secret").Code)
}

func TestBillingEmail_RequiresInternalAuth(t *testing.T) {
	r := billingRouter(func(context.Context, string, string) error { t.Fatal("called"); return nil })
	require.Equal(t, http.StatusUnauthorized, doBilling(r, "11111111-1111-1111-1111-111111111111", `{"email":"a@b.co"}`, "").Code)
}

func TestBillingEmail_FailureIs500SoCallerRetries(t *testing.T) {
	r := billingRouter(func(context.Context, string, string) error { return errors.New("stripe down") })
	require.Equal(t, http.StatusInternalServerError, doBilling(r, "11111111-1111-1111-1111-111111111111", `{"email":"a@b.co"}`, "secret").Code)
}
