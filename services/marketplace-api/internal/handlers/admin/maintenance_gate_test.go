package admin_test

import (
	"io"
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
	"github.com/mark8ly/marketplace-api/internal/maintenance"
)

var adminOn = maintenance.State{Active: true, Surfaces: []string{maintenance.Admin}}

// maintenanceExempt are the writes that stay open while the admin surface is
// in maintenance: signing in and out (and /mobile/admin/auth/*), and the internal shipment-tracking cron
// that records progress on orders already placed, and the in-store quote and
// receipt, which create nothing. Recording an in-store sale stays closed: the
// route walk below refuses POST /admin/stores/:storeId/in-store/sales.
var maintenanceExempt = map[string]bool{
	"POST /admin/break-glass/login":                             true,
	"POST /internal/shipments/tracking/sync":                    true,
	"DELETE /admin/account/sessions/:id":                        true,
	"POST /admin/stores/:storeId/in-store/quote":                true,
	"POST /admin/stores/:storeId/in-store/sales/:id/receipt":    true,
	"POST /mobile/admin/stores/:storeId/push-tokens":            true,
	"DELETE /mobile/admin/stores/:storeId/push-tokens/:tokenId": true,
}

// Every admin write is refused with the maintenance 503 while the admin
// surface is closed; every read, and the exempt writes, are not. Off, nothing
// is refused for maintenance.
func TestAdminWritesClosedForMaintenance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, state := range []maintenance.State{adminOn, {}, {Active: true, Surfaces: []string{maintenance.Storefront}}} {
		var deps admin.Deps
		depsfill.Struct(&deps)
		owner(&deps)
		deps.Maintenance = maintenance.Static(state)
		build := func() *gin.Engine {
			e := gin.New()
			e.Use(gin.RecoveryWithWriter(io.Discard))
			admin.RegisterAdmin(e.Group(""), deps)
			return e
		}
		if n := requireMaintenanceGate(t, build, state.Blocks(maintenance.Admin)); n < 100 {
			t.Fatalf("only %d admin routes exercised", n)
		}

		var mobile admin.MobileDeps
		depsfill.Struct(&mobile)
		owner(&mobile.Deps)
		mobile.Maintenance = maintenance.Static(state)
		mobile.TokenVerifier = &auth.FakeVerifier{UserID: "owner-1"}
		mobile.TenantMembershipChecker = ownerFGA()
		buildMobile := func() *gin.Engine {
			e := gin.New()
			e.Use(gin.RecoveryWithWriter(io.Discard))
			admin.RegisterAdminMobile(e.Group(""), mobile)
			return e
		}
		if n := requireMaintenanceGate(t, buildMobile, state.Blocks(maintenance.Admin)); n < 10 {
			t.Fatalf("only %d mobile admin routes exercised", n)
		}
	}
}

func ownerFGA() *authz.FakeClient {
	f := authz.NewFakeClient()
	f.Grant("owner-1", authz.RoleOwner, "tenant-1")
	return f
}

func owner(deps *admin.Deps) {
	deps.AuthzMiddleware = authz.NewMiddleware(ownerFGA(), nil)
	deps.StoresMiddleware = func(c *gin.Context) { c.Next() }
	deps.SubscriptionStatusLoader = nil
	deps.SubscriptionReadOnlyGate = nil
	deps.TenantGate = nil
	deps.InternalSecret = ""
	deps.AuditIngestSecret = ""
}

func requireMaintenanceGate(t *testing.T, build func() *gin.Engine, closed bool) int {
	t.Helper()
	n := 0
	for _, r := range build().Routes() {
		path := r.Path
		for _, seg := range strings.Split(r.Path, "/") {
			if strings.HasPrefix(seg, ":") || strings.HasPrefix(seg, "*") {
				path = strings.Replace(path, seg, uuid.NewString(), 1)
			}
		}
		req := httptest.NewRequest(r.Method, path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-Id", "owner-1")
		req.Header.Set("X-Tenant-Id", "tenant-1")
		req.Header.Set(auth.ActingTenantHeader, "tenant-1")
		req.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		build().ServeHTTP(w, req)
		n++

		refused := w.Code == http.StatusServiceUnavailable && strings.Contains(w.Body.String(), `"error":"maintenance"`)
		write := r.Method != http.MethodGet && r.Method != http.MethodHead
		signIn := strings.HasPrefix(r.Path, "/mobile/admin/auth/")
		want := closed && write && !signIn && !maintenanceExempt[r.Method+" "+r.Path]
		if refused != want {
			t.Errorf("%s %s: refused for maintenance = %v, want %v (status %d)", r.Method, r.Path, refused, want, w.Code)
		}
		if refused && w.Header().Get("Retry-After") != "120" {
			t.Errorf("%s %s: no Retry-After", r.Method, r.Path)
		}
	}
	return n
}
