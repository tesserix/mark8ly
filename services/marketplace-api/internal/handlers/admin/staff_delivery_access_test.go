package admin_test

import (
	"net/http"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/authz"
)

// Staff fulfil orders, and the order page reads delivery settings (couriers,
// manual mode) before a shipment can be recorded. Changing them stays admin.
func TestStaffReadsButCannotChangeDeliverySettings(t *testing.T) {
	routers, rec := viewerRouters(t)
	rec.FakeClient.Grant(viewerUserID, authz.RoleStaff, viewerTenantID)
	build := routers["web"]
	if _, denied, status := viewerVerdict(rec, build, http.MethodGet, "/admin/stores/:storeId/settings/delivery"); denied {
		t.Fatalf("staff refused delivery settings read (status %d)", status)
	}
	if _, denied, status := viewerVerdict(rec, build, http.MethodPut, "/admin/stores/:storeId/settings/delivery/mode"); !denied {
		t.Fatalf("staff not refused delivery mode change (status %d)", status)
	}
}
