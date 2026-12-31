package invitation

import (
	"context"
	"net/http"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/platform/authz"
)

func removeInput(email, actor string) RemoveMemberInput {
	return RemoveMemberInput{TenantID: "tid-1", TargetEmail: email, ActorUID: actor}
}

func TestRemoveMember_OwnerRemovesStaff(t *testing.T) {
	f := newTransferFixture(t)
	ctx := context.Background()
	// A role change leaves the old tuple behind; removal must clear every role.
	if err := f.fga.WriteRole(ctx, "uid-staff", authz.RoleViewer, "tid-1"); err != nil {
		t.Fatal(err)
	}

	if err := f.svc.RemoveMember(ctx, removeInput("Staff@Example.com", "uid-owner")); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	if f.fga.HasMembership("uid-staff", "tid-1") {
		t.Error("staff still has a role on the tenant")
	}
	if !f.invites.removed["staff@example.com"] {
		t.Error("the member row was not marked removed, so the Team page still lists them")
	}
	if !f.hasEvent("staff.removed") {
		t.Errorf("no staff.removed audit event; got %v", f.events)
	}
	if got := f.sender.to("staff@example.com"); len(got) != 1 {
		t.Errorf("removed member got %d emails, want 1", len(got))
	}
}

func TestRemoveMember_ClearsEmailKeyAndStoreRole(t *testing.T) {
	f := newTransferFixture(t)
	ctx := context.Background()
	sid := "00000000-0000-0000-0000-0000000000a1"
	inv := member("tid-1", "clerk@example.com", "staff", "uid-clerk")
	inv.StoreID = &sid
	f.invites.members["clerk@example.com"] = inv
	for _, k := range []string{"uid-clerk", "clerk@example.com"} {
		if err := f.fga.WriteRoleObject(ctx, k, "staff", "store", sid); err != nil {
			t.Fatal(err)
		}
		if err := f.fga.WriteRole(ctx, k, authz.RoleViewer, "tid-1"); err != nil {
			t.Fatal(err)
		}
	}

	if err := f.svc.RemoveMember(ctx, removeInput("clerk@example.com", "uid-owner")); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	for _, k := range []string{"uid-clerk", "clerk@example.com"} {
		if f.fga.HasStoreRole(k, "staff", sid) {
			t.Errorf("%s still has the store role", k)
		}
		if f.fga.HasMembership(k, "tid-1") {
			t.Errorf("%s still has a tenant role", k)
		}
	}
}

func TestRemoveMember_Refusals(t *testing.T) {
	cases := []struct {
		name, email, actor, wantCode string
	}{
		{"owner cannot be removed", "owner@example.com", "uid-admin", "forbidden"},
		{"admin cannot remove an admin", "admin@example.com", "uid-admin", "forbidden"},
		{"staff cannot remove anyone", "admin@example.com", "uid-staff", "forbidden"},
		{"nobody removes themselves", "staff@example.com", "uid-staff", "forbidden"},
		{"unknown member", "nobody@example.com", "uid-owner", "member_not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newTransferFixture(t)
			err := f.svc.RemoveMember(context.Background(), removeInput(tc.email, tc.actor))
			if got := appCode(err); got != tc.wantCode {
				t.Fatalf("code = %q (%v), want %q", got, err, tc.wantCode)
			}
			if len(f.invites.removed) != 0 {
				t.Error("a refused removal still removed someone")
			}
		})
	}
}

func TestRemoveMember_AdminRemovesStaff(t *testing.T) {
	f := newTransferFixture(t)
	if err := f.svc.RemoveMember(context.Background(), removeInput("staff@example.com", "uid-admin")); err != nil {
		t.Fatalf("admin removing staff: %v", err)
	}
	if f.fga.HasMembership("uid-staff", "tid-1") {
		t.Error("staff still has a role")
	}
}

func TestRemoveMember_CancelsTransferToThem(t *testing.T) {
	f := newTransferFixture(t)
	ctx := context.Background()
	if _, err := f.svc.StartTransfer(ctx, "tid-1", "uid-owner", "admin@example.com"); err != nil {
		t.Fatalf("StartTransfer: %v", err)
	}

	if err := f.svc.RemoveMember(ctx, removeInput("admin@example.com", "uid-owner")); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	if tr, _ := f.repo.Active(ctx, "tid-1"); tr != nil {
		t.Fatalf("transfer to the removed admin is still %s", tr.Status)
	}
	if !f.hasEvent("ownership.transfer_cancelled") {
		t.Errorf("no cancel event; got %v", f.events)
	}
}

func TestRemoveMemberHandler(t *testing.T) {
	f := newAcceptFixture(t)
	r := transferRouter(f)
	const path = "/internal/tenants/tid-1/members/remove"

	if w := call(r, http.MethodPost, path, `{"uid":"uid-staff","email":"admin@example.com"}`); w.Code != 403 || errCode(t, w) != "forbidden" {
		t.Fatalf("staff removing admin: %d %s", w.Code, w.Body)
	}
	if w := call(r, http.MethodPost, path, `not json`); w.Code != 400 {
		t.Fatalf("bad body: %d", w.Code)
	}
	if w := call(r, http.MethodPost, path, `{"uid":"uid-owner","email":"staff@example.com"}`); w.Code != 204 {
		t.Fatalf("owner removing staff: %d %s", w.Code, w.Body)
	}
	if f.fga.HasMembership("uid-staff", "tid-1") {
		t.Fatal("staff still a member")
	}
}
