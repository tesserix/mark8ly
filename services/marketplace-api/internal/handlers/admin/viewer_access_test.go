package admin_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/depsfill"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
)

// A viewer reads the business (owner decision, 2026-12-07) and changes
// nothing: no writes, no bulk exports, no settings. These walk the real web
// and mobile route tables, so a route added tomorrow is covered without
// anyone remembering to list it. The handlers are zero-value stand-ins: only
// the authz gate's verdict is asserted (recordingClient, cashier_gate_test.go).

// viewerWriteAllowlist holds "METHOD /path" templates a viewer may call.
// Adding to it is an owner decision. The only entries register or remove
// the caller's own device for push notifications (gated RoleViewer since
// #1104, before viewers could read); they change no business data.
var viewerWriteAllowlist = map[string]bool{
	"POST /mobile/admin/stores/:storeId/push-tokens":            true,
	"DELETE /mobile/admin/stores/:storeId/push-tokens/:tokenId": true,
}

// notRoleGated are routes outside the tenant-role model altogether, so no
// role gate is expected: shared-secret callers, pre-auth sign-in, and the
// signed-in person's own account (any member may delete themselves; Apple
// requires it, platform-api decides owner teardown).
func notRoleGated(path string) bool {
	return strings.HasPrefix(path, "/internal/") ||
		strings.Contains(path, "break-glass") ||
		strings.HasPrefix(path, "/mobile/admin/auth/") ||
		userScoped[path]
}

// viewerStaffOnlyReads are GET templates that stay staff or above: bulk
// exports, audit and import history, recovery data, store configuration and
// billing. Every GET under /settings/ is treated as listed too.
var viewerStaffOnlyReads = []string{
	"/admin/stores/:storeId/products/export.csv",
	"/admin/stores/:storeId/audit-logs",
	"/admin/stores/:storeId/audit-logs/export",
	"/admin/stores/:storeId/csv-imports",
	"/admin/stores/:storeId/csv-imports/:id",
	"/admin/stores/:storeId/csv-imports/:id/errors",
	"/admin/stores/:storeId/abandoned-carts",
	"/admin/stores/:storeId/abandoned-carts/:id",
	"/admin/stores/:storeId/webhooks",
	"/admin/stores/:storeId/webhooks/:id/deliveries",
	"/admin/stores/:storeId/api-keys",
	"/admin/stores/:storeId/branding",
	"/admin/stores/:storeId/pages",
	"/admin/stores/:storeId/pages/:id",
	"/admin/stores/:storeId/domains",
	"/admin/stores/:storeId/warehouses",
	"/admin/stores/:storeId/in-store/settings",
	"/admin/stores/:storeId/subscription",
	"/admin/stores/:storeId/subscription/invoices",
	"/admin/stores/:storeId/subscription/change-plan/preflight",
	"/admin/stores/:storeId/subscription/complete-action",
	"/admin/tenants/:tenantId/sso/config",
	"/mobile/admin/stores/:storeId/audit-logs",
	"/mobile/admin/stores/:storeId/branding",
}

const viewerUserID, viewerTenantID = "viewer-1", "tenant-1"

func viewerRouters(t *testing.T) (map[string]func() *gin.Engine, *recordingClient) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	fake := authz.NewFakeClient()
	fake.Grant(viewerUserID, authz.RoleViewer, viewerTenantID)
	rec := &recordingClient{FakeClient: fake}

	var deps admin.MobileDeps
	depsfill.Struct(&deps)
	deps.AuthzMiddleware = authz.NewMiddleware(rec, nil)
	deps.TokenVerifier = &auth.FakeVerifier{UserID: viewerUserID}
	deps.TenantMembershipChecker = fake
	deps.TenantMembershipLogger = nil
	deps.StoresMiddleware = func(c *gin.Context) { c.Next() }
	deps.SubscriptionStatusLoader = nil
	deps.SubscriptionReadOnlyGate = nil
	deps.TenantGate = nil
	deps.InternalSecret = ""

	// Rebuilt per request: the mobile per-user rate limiter (burst 10)
	// would otherwise answer 429 from the eleventh route on.
	return map[string]func() *gin.Engine{
		"web": func() *gin.Engine {
			e := gin.New()
			e.Use(gin.Recovery())
			admin.RegisterAdmin(e.Group(""), deps.Deps)
			return e
		},
		"mobile": func() *gin.Engine {
			e := gin.New()
			e.Use(gin.Recovery())
			admin.RegisterAdminMobile(e.Group(""), deps)
			return e
		},
	}, rec
}

// viewerVerdict sends method+template (params filled with uuids) as the
// viewer and reports whether a role gate ran and refused it.
func viewerVerdict(rec *recordingClient, build func() *gin.Engine, method, template string) (gated, denied bool, status int) {
	path := template
	for _, seg := range strings.Split(template, "/") {
		if strings.HasPrefix(seg, ":") || strings.HasPrefix(seg, "*") {
			path = strings.Replace(path, seg, uuid.NewString(), 1)
		}
	}
	rec.reset()
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-Id", viewerUserID)
	req.Header.Set("X-Tenant-Id", viewerTenantID)
	req.Header.Set(auth.ActingTenantHeader, viewerTenantID)
	req.Header.Set("Authorization", "Bearer test")
	w := httptest.NewRecorder()
	build().ServeHTTP(w, req)
	return rec.checks > 0, rec.checks > 0 && rec.lastDeny && w.Code == http.StatusNotFound, w.Code
}

// Every non-GET route on both tables must be refused to a viewer by a role
// gate. Attaching a *ViewRole (now viewer) to a write route fails here.
func TestViewerCannotCallAnyWriteRoute(t *testing.T) {
	routers, rec := viewerRouters(t)
	for name, build := range routers {
		checked := 0
		for _, r := range build().Routes() {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || notRoleGated(r.Path) {
				continue
			}
			key := r.Method + " " + r.Path
			_, denied, status := viewerVerdict(rec, build, r.Method, r.Path)
			checked++
			if viewerWriteAllowlist[key] {
				if denied {
					t.Errorf("%s %s is allowlisted for viewers but refused; drop it from the allowlist", name, key)
				}
				continue
			}
			if !denied {
				t.Errorf("%s %s: viewer not refused by a role gate (status %d)", name, key, status)
			}
		}
		if (name == "web" && checked < 100) || checked < 10 {
			t.Fatalf("%s: only %d write routes exercised; the route table did not mount", name, checked)
		}
	}
}

// Bulk exports, settings, history and billing reads stay staff or above.
func TestViewerCannotReadStaffOnlyData(t *testing.T) {
	want := make(map[string]bool, len(viewerStaffOnlyReads))
	for _, p := range viewerStaffOnlyReads {
		want[p] = true
	}
	seen := map[string]bool{}
	routers, rec := viewerRouters(t)
	for name, build := range routers {
		for _, r := range build().Routes() {
			if r.Method != http.MethodGet || !(want[r.Path] || strings.Contains(r.Path, "/settings/")) {
				continue
			}
			seen[r.Path] = true
			if _, denied, status := viewerVerdict(rec, build, r.Method, r.Path); !denied {
				t.Errorf("%s GET %s: viewer not refused (status %d)", name, r.Path, status)
			}
		}
	}
	for p := range want {
		if !seen[p] {
			t.Errorf("staff-only read %s is not registered; update viewerStaffOnlyReads", p)
		}
	}
}

func TestViewerCanReadBusinessData(t *testing.T) {
	routers, rec := viewerRouters(t)
	for _, path := range []string{
		"/admin/stores/:storeId/dashboard",
		"/admin/stores/:storeId/dashboard/metrics/sales",
		"/admin/stores/:storeId/dashboard/setup-progress",
		"/admin/stores/:storeId/products",
		"/admin/stores/:storeId/products/:id",
		"/admin/stores/:storeId/products/:id/personalisation-fields",
		"/admin/stores/:storeId/categories",
		"/admin/stores/:storeId/orders",
		"/admin/stores/:storeId/orders/:id",
		"/admin/stores/:storeId/orders/:id/shipments",
		"/admin/stores/:storeId/returns",
		"/admin/stores/:storeId/customers",
		"/admin/stores/:storeId/customers/:id",
		"/admin/stores/:storeId/reviews",
		"/admin/stores/:storeId/campaigns",
		"/admin/stores/:storeId/segments",
		"/admin/stores/:storeId/coupons",
		"/admin/stores/:storeId/coupons/:id",
		"/admin/stores/:storeId/gift-cards",
		"/admin/stores/:storeId/gift-cards/:id",
		"/admin/stores/:storeId/loyalty/program",
		"/admin/stores/:storeId/loyalty/members",
		"/admin/stores/:storeId/notifications",
		"/admin/stores/:storeId/notifications/unread-count",
		"/admin/stores/:storeId/notification-preferences",
		"/admin/stores/:storeId/tickets",
		"/admin/stores/:storeId/tickets/:id",
		"/admin/account",
		"/admin/account/sessions",
		"/mobile/admin/stores/:storeId/orders",
		"/mobile/admin/stores/:storeId/gift-cards",
		"/mobile/admin/stores/:storeId/gift-cards/:id",
	} {
		build := routers["web"]
		if strings.HasPrefix(path, "/mobile/") {
			build = routers["mobile"]
		}
		gated, denied, status := viewerVerdict(rec, build, http.MethodGet, path)
		if !gated || denied {
			t.Errorf("viewer should read GET %s (gated %v, status %d)", path, gated, status)
		}
	}
}
