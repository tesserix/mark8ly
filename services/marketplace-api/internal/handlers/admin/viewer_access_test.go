package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/depsfill"
)

// A viewer reads the business (owner decision, 2026-12-07) and changes
// nothing: no writes, no bulk exports, no settings. These pin the authz
// gate on the real web route table; the handlers behind it are zero-value
// stand-ins, so only the gate's verdict is asserted.

// recordingAuthz remembers the verdict of the last Check.
type recordingAuthz struct {
	*authz.FakeClient
	mu      sync.Mutex
	allowed *bool
}

func (r *recordingAuthz) Check(ctx context.Context, userID, relation, tenantID string) (bool, error) {
	ok, err := r.FakeClient.Check(ctx, userID, relation, tenantID)
	r.mu.Lock()
	r.allowed = &ok
	r.mu.Unlock()
	return ok, err
}

func viewerGate(t *testing.T, method, path string) (allowed bool, status int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	userID, tenantID, storeID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	fga := &recordingAuthz{FakeClient: authz.NewFakeClient()}
	fga.Grant(userID, authz.RoleViewer, tenantID)

	var deps Deps
	depsfill.Struct(&deps)
	deps.AuthzMiddleware = authz.NewMiddleware(fga, nil)
	r := gin.New()
	r.Use(gin.CustomRecovery(func(c *gin.Context, _ any) { c.AbortWithStatus(http.StatusTeapot) }))
	RegisterAdmin(r.Group("/api/v1"), deps)

	req := httptest.NewRequest(method, "/api/v1/admin"+replaceStore(path, storeID), nil)
	req.Header.Set("X-User-Id", userID)
	req.Header.Set("X-Tenant-Id", tenantID)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.NotNil(t, fga.allowed, "%s %s never reached an authz check — is the route registered?", method, path)
	return *fga.allowed, w.Code
}

func replaceStore(path, storeID string) string {
	const p = "/stores/S"
	if len(path) >= len(p) && path[:len(p)] == p {
		return "/stores/" + storeID + path[len(p):]
	}
	return path
}

func TestViewerCanReadBusinessData(t *testing.T) {
	for _, path := range []string{
		"/stores/S/dashboard",
		"/stores/S/dashboard/metrics/sales",
		"/stores/S/dashboard/setup-progress",
		"/stores/S/products",
		"/stores/S/products/p1",
		"/stores/S/products/p1/personalisation-fields",
		"/stores/S/categories",
		"/stores/S/orders",
		"/stores/S/orders/o1",
		"/stores/S/orders/o1/shipments",
		"/stores/S/returns",
		"/stores/S/customers",
		"/stores/S/customers/c1",
		"/stores/S/reviews",
		"/stores/S/campaigns",
		"/stores/S/segments",
		"/stores/S/coupons",
		"/stores/S/coupons/x1",
		"/stores/S/gift-cards",
		"/stores/S/loyalty/program",
		"/stores/S/loyalty/members",
		"/stores/S/notifications",
		"/stores/S/notifications/unread-count",
		"/stores/S/notification-preferences",
		"/stores/S/tickets",
		"/stores/S/tickets/t1",
		"/account",
		"/account/sessions",
	} {
		allowed, _ := viewerGate(t, http.MethodGet, path)
		require.True(t, allowed, "viewer should read GET %s", path)
	}
}

func TestViewerCannotWrite(t *testing.T) {
	for _, rt := range [][2]string{
		{http.MethodPost, "/stores/S/products"},
		{http.MethodPatch, "/stores/S/products/p1"},
		{http.MethodPost, "/stores/S/categories"},
		{http.MethodPost, "/stores/S/orders/o1/confirm"},
		{http.MethodPost, "/stores/S/orders/o1/refund"},
		{http.MethodPost, "/stores/S/returns/r1/approve"},
		{http.MethodPatch, "/stores/S/customers/c1/tags"},
		{http.MethodPost, "/stores/S/reviews/v1/approve"},
		{http.MethodPost, "/stores/S/campaigns"},
		{http.MethodPost, "/stores/S/coupons"},
		{http.MethodPost, "/stores/S/gift-cards"},
		{http.MethodPut, "/stores/S/loyalty/program"},
		{http.MethodPatch, "/stores/S/notifications/read-all"},
		{http.MethodPatch, "/stores/S/notification-preferences"},
		{http.MethodPost, "/stores/S/tickets"},
		{http.MethodPatch, "/account"},
	} {
		allowed, status := viewerGate(t, rt[0], rt[1])
		require.False(t, allowed, "viewer must not %s %s", rt[0], rt[1])
		require.Equal(t, http.StatusNotFound, status, "%s %s", rt[0], rt[1])
	}
}

// Bulk downloads of customer or catalogue data and every settings read stay
// staff or above.
func TestViewerCannotExportOrReadSettings(t *testing.T) {
	for _, path := range []string{
		"/stores/S/products/export.csv",
		"/stores/S/audit-logs/export",
		"/stores/S/audit-logs",
		"/stores/S/csv-imports",
		"/stores/S/abandoned-carts",
		"/stores/S/settings/supported-providers",
		"/stores/S/settings/payments",
		"/stores/S/settings/shipping",
		"/stores/S/settings/delivery",
		"/stores/S/warehouses",
		"/stores/S/domains",
		"/stores/S/in-store/settings",
		"/stores/S/subscription",
		"/stores/S/webhooks",
		"/stores/S/branding",
		"/stores/S/pages",
	} {
		allowed, status := viewerGate(t, http.MethodGet, path)
		require.False(t, allowed, "viewer must not GET %s", path)
		require.Equal(t, http.StatusNotFound, status, "GET %s", path)
	}
}
