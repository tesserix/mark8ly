//go:build integration

package pg_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	adminauthz "github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/authz/pg"
	platformauthz "github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// Both interfaces, checked at compile time.
var (
	_ platformauthz.Client = (*pg.Roles)(nil)
	_ adminauthz.Client    = (*pg.Roles)(nil).Admin()
)

var (
	tenantRoles = []string{"owner", "admin", "staff", "viewer", "cashier"}
	storeRoles  = []string{"owner", "manager", "staff", "viewer"}
)

// Hand-derived from infra/openfga/model.fga: relation -> the direct tenant
// roles that satisfy it.
var tenantTruth = map[string][]string{
	"owner":              {"owner"},
	"admin":              {"owner", "admin"},
	"staff":              {"owner", "admin", "staff"},
	"viewer":             {"owner", "admin", "staff", "viewer"},
	"cashier":            {"cashier"},
	"member":             {"owner", "admin", "staff", "viewer", "cashier"},
	"can_sell_in_store":  {"owner", "admin", "staff", "cashier"},
	"can_view_settings":  {"owner", "admin", "staff", "viewer"},
	"can_edit_settings":  {"owner", "admin"},
	"can_invite_members": {"owner", "admin"},
	"can_manage_stores":  {"owner", "admin"},
}

// Store relation -> (direct store roles, tenant roles inherited via parent).
var storeTruth = map[string]struct{ store, tenant []string }{
	"owner":                   {[]string{"owner"}, nil},
	"manager":                 {[]string{"manager"}, nil},
	"staff":                   {[]string{"staff"}, nil},
	"viewer":                  {[]string{"viewer"}, nil},
	"tenant_admin":            {nil, []string{"owner", "admin"}},
	"tenant_owner":            {nil, []string{"owner"}},
	"member":                  {storeRoles, tenantRoles},
	"can_view_store":          {storeRoles, tenantRoles},
	"can_edit_store_settings": {[]string{"owner", "manager"}, []string{"owner", "admin"}},
	"can_manage_catalog":      {[]string{"owner", "manager", "staff"}, []string{"owner", "admin"}},
}

func newRoles(t *testing.T) (*pg.Roles, uuid.UUID, uuid.UUID) {
	t.Helper()
	gdb := testdb.NewDB(t, "tenant_members", "store_members")
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, gdb, tenantID, storeID)
	return pg.New(sqlDB), tenantID, storeID
}

func TestRolesMatchModel(t *testing.T) {
	ctx := context.Background()
	r, tenantID, storeID := newRoles(t)
	tid, sid := tenantID.String(), storeID.String()

	tenantUser := map[string]string{}
	for _, role := range tenantRoles {
		u := "tu-" + role
		if err := r.WriteRoleObject(ctx, u, role, "tenant", tid); err != nil {
			t.Fatalf("seed tenant %s: %v", role, err)
		}
		tenantUser[role] = u
	}
	storeUser := map[string]string{}
	for _, role := range storeRoles {
		u := "su-" + role
		if err := r.WriteRoleObject(ctx, u, role, "store", sid); err != nil {
			t.Fatalf("seed store %s: %v", role, err)
		}
		storeUser[role] = u
	}

	for rel, holders := range tenantTruth {
		for _, role := range tenantRoles {
			got, err := r.Check(ctx, tenantUser[role], rel, tid)
			if err != nil {
				t.Fatalf("Check(%s, %s): %v", role, rel, err)
			}
			if want := slices.Contains(holders, role); got != want {
				t.Errorf("tenant %s %s = %v, want %v", role, rel, got, want)
			}
		}
		// Store-only roles never reach a tenant relation.
		if got, _ := r.Check(ctx, storeUser["owner"], rel, tid); got {
			t.Errorf("store owner has tenant %s", rel)
		}
	}

	for rel, truth := range storeTruth {
		for _, role := range storeRoles {
			got, err := r.CheckObject(ctx, storeUser[role], rel, "store", sid)
			if err != nil {
				t.Fatalf("CheckObject(store %s, %s): %v", role, rel, err)
			}
			if want := slices.Contains(truth.store, role); got != want {
				t.Errorf("store %s %s = %v, want %v", role, rel, got, want)
			}
		}
		for _, role := range tenantRoles {
			got, err := r.CheckObject(ctx, tenantUser[role], rel, "store", sid)
			if err != nil {
				t.Fatalf("CheckObject(tenant %s, %s): %v", role, rel, err)
			}
			if want := slices.Contains(truth.tenant, role); got != want {
				t.Errorf("tenant %s via parent: store %s = %v, want %v", role, rel, got, want)
			}
		}
	}

	t.Run("membership of another tenant does not reach this store", func(t *testing.T) {
		other := uuid.NewString()
		if err := r.WriteOwnership(ctx, "outsider", other); err != nil {
			t.Fatal(err)
		}
		if got, _ := r.CheckObject(ctx, "outsider", "can_manage_catalog", "store", sid); got {
			t.Error("owner of another tenant can manage this store's catalog")
		}
		if got, _ := r.Check(ctx, "outsider", "member", tid); got {
			t.Error("owner of another tenant is a member of this one")
		}
	})

	t.Run("malformed and unknown ids deny", func(t *testing.T) {
		for _, id := range []string{"not-a-uuid", uuid.NewString()} {
			if got, err := r.Check(ctx, tenantUser["owner"], "owner", id); got || err != nil {
				t.Errorf("Check(tenant %q) = %v, %v; want false, nil", id, got, err)
			}
			if got, err := r.CheckObject(ctx, tenantUser["owner"], "member", "store", id); got || err != nil {
				t.Errorf("CheckObject(store %q) = %v, %v; want false, nil", id, got, err)
			}
		}
	})

	t.Run("unknown relation is an error", func(t *testing.T) {
		if _, err := r.Check(ctx, tenantUser["owner"], "can_fly", tid); err == nil {
			t.Error("Check(can_fly) = nil error")
		}
		if _, err := r.CheckObject(ctx, tenantUser["owner"], "member", "vendor", tid); err == nil {
			t.Error("CheckObject(vendor) = nil error")
		}
	})
}

func TestRolesGetRolePriority(t *testing.T) {
	ctx := context.Background()
	r, tenantID, _ := newRoles(t)
	tid := tenantID.String()
	admin := r.Admin()

	// Each user holds its role plus every lower one; GetRole returns the top.
	// Cashier is last: a cashier who is also a viewer is a viewer.
	for i, role := range tenantRoles {
		u := "gr-" + role
		for _, held := range tenantRoles[i:] {
			if err := r.WriteRole(ctx, u, platformauthz.Role(held), tid); err != nil {
				t.Fatal(err)
			}
		}
		got, err := r.GetRole(ctx, u, tid)
		if err != nil || string(got) != role {
			t.Errorf("platform GetRole(%s) = %q, %v; want %q", u, got, err, role)
		}
		gotAdmin, err := admin.GetRole(ctx, u, tid)
		if err != nil || string(gotAdmin) != role {
			t.Errorf("admin GetRole(%s) = %q, %v; want %q", u, gotAdmin, err, role)
		}
	}

	if got, err := r.GetRole(ctx, "nobody", tid); got != "" || err != nil {
		t.Errorf("GetRole(nobody) = %q, %v; want empty", got, err)
	}
	if err := admin.WriteRole(ctx, "u", "superuser", tid); err == nil {
		t.Error("WriteRole(superuser) = nil error")
	}
	// Idempotent, as the FGA client tolerates an existing tuple.
	if err := admin.WriteRole(ctx, "gr-owner", adminauthz.RoleOwner, tid); err != nil {
		t.Errorf("repeat WriteRole: %v", err)
	}
	if ok, err := admin.CheckMembership(ctx, "gr-cashier", tid); !ok || err != nil {
		t.Errorf("admin CheckMembership(cashier) = %v, %v", ok, err)
	}
}

func TestRolesListAndDelete(t *testing.T) {
	ctx := context.Background()
	r, tenantID, storeID := newRoles(t)
	tid := tenantID.String()
	other := uuid.NewString()

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(r.WriteOwnership(ctx, "alice", tid))
	must(r.WriteRole(ctx, "alice", platformauthz.RoleStaff, tid))
	must(r.WriteRole(ctx, "bob", platformauthz.RoleCashier, tid))
	must(r.WriteRole(ctx, "alice", platformauthz.RoleViewer, other))
	// Parent writes are no-ops: the parent is stores.tenant_id.
	must(r.WriteStoreParent(ctx, storeID.String(), tid))
	must(r.DeleteStoreParent(ctx, storeID.String(), tid))

	tenants, err := r.ListMemberTenants(ctx, "alice")
	must(err)
	slices.Sort(tenants)
	want := []string{tid, other}
	slices.Sort(want)
	if !slices.Equal(tenants, want) {
		t.Errorf("ListMemberTenants(alice) = %v, want %v", tenants, want)
	}
	if got, _ := r.ListMemberTenants(ctx, "nobody"); len(got) != 0 {
		t.Errorf("ListMemberTenants(nobody) = %v", got)
	}

	members, err := r.ListTenantMembers(ctx, tid)
	must(err)
	wantMembers := []platformauthz.Member{
		{UserID: "alice", Relation: "owner"},
		{UserID: "alice", Relation: "staff"},
		{UserID: "bob", Relation: "cashier"},
	}
	sortMembers := func(m []platformauthz.Member) {
		slices.SortFunc(m, func(a, b platformauthz.Member) int {
			if a.UserID != b.UserID {
				return strings.Compare(a.UserID, b.UserID)
			}
			return strings.Compare(a.Relation, b.Relation)
		})
	}
	sortMembers(members)
	if !slices.Equal(members, wantMembers) {
		t.Errorf("ListTenantMembers = %v, want %v", members, wantMembers)
	}

	must(r.DeleteTuple(ctx, "alice", "owner", tid))
	must(r.DeleteTuple(ctx, "alice", "owner", tid)) // idempotent
	must(r.DeleteTuple(ctx, "alice", "owner", "not-a-uuid"))
	if role, _ := r.GetRole(ctx, "alice", tid); role != platformauthz.RoleStaff {
		t.Errorf("after deleting owner, GetRole(alice) = %q, want staff", role)
	}
	if ok, _ := r.Check(ctx, "alice", "can_edit_settings", tid); ok {
		t.Error("alice can still edit settings after owner deleted")
	}
}
