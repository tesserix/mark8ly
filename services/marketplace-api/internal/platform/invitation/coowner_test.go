package invitation

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
)

// --- doubles -----------------------------------------------------------

type memOwnerChangeRepo struct {
	mu   sync.Mutex
	rows map[string]*OwnerChange
	seq  int
}

func (m *memOwnerChangeRepo) Create(_ context.Context, c *OwnerChange) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.TenantID == c.TenantID && r.Status == OwnerChangeAwaitingCode {
			return apperrors.Conflict("owner_change_active", "a co-owner change is already waiting for its code")
		}
	}
	m.seq++
	c.ID = "oc-" + string(rune('0'+m.seq))
	cp := *c
	m.rows[c.ID] = &cp
	return nil
}

func (m *memOwnerChangeRepo) Active(_ context.Context, tenantID string) (*OwnerChange, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.TenantID == tenantID && r.Status == OwnerChangeAwaitingCode {
			cp := *r
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memOwnerChangeRepo) BumpAttempts(_ context.Context, id string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[id]
	if r == nil || r.Status != OwnerChangeAwaitingCode {
		return 0, errNoOwnerChange()
	}
	r.CodeAttempts++
	return r.CodeAttempts, nil
}

func (m *memOwnerChangeRepo) Save(_ context.Context, c *OwnerChange, from string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.rows[c.ID]; r == nil || r.Status != from {
		return errNoOwnerChange()
	}
	cp := *c
	m.rows[c.ID] = &cp
	return nil
}

// SetOwnerLabel mirrors the gorm version: enforce the cap, guard on the
// current label, then relabel.
func (r *transferInviteRepo) SetOwnerLabel(_ context.Context, tenantID, email, from, to, primaryEmail string, maxCoOwners int) error {
	k := strings.ToLower(email)
	inv, ok := r.members[k]
	if !ok || inv.TenantID != tenantID || !strings.EqualFold(inv.Role, from) {
		return apperrors.New(409, "member_changed", "this teammate's role changed; refresh and try again")
	}
	if to == "owner" {
		n := 0
		for e, m := range r.members {
			if strings.EqualFold(m.Role, "owner") && !strings.EqualFold(e, primaryEmail) {
				n++
			}
		}
		if n >= maxCoOwners {
			return errTooManyOwners()
		}
	}
	inv.Role = to
	return nil
}

func (r *transferInviteRepo) ListAcceptedByTenant(_ context.Context, tenantID string) ([]Invitation, error) {
	var out []Invitation
	for _, m := range r.members {
		if m.TenantID == tenantID {
			out = append(out, *m)
		}
	}
	return out, nil
}

func newCoOwnerFixture(t *testing.T) *transferFixture {
	t.Helper()
	f := newTransferFixture(t)
	f.invites.members["admin2@example.com"] = member("tid-1", "admin2@example.com", "admin", "uid-admin2")
	f.invites.members["admin3@example.com"] = member("tid-1", "admin3@example.com", "admin", "uid-admin3")
	for _, u := range []string{"uid-admin2", "uid-admin3"} {
		if err := f.fga.WriteRole(context.Background(), u, authz.RoleAdmin, "tid-1"); err != nil {
			t.Fatal(err)
		}
	}
	f.svc.ownerChangeRepo = &memOwnerChangeRepo{rows: map[string]*OwnerChange{}}
	return f
}

// grant runs start + confirm as actor and fails the test on error.
func (f *transferFixture) change(t *testing.T, actorUID, actorEmail, action, target string) {
	t.Helper()
	ctx := context.Background()
	if err := f.svc.StartOwnerChange(ctx, "tid-1", actorUID, action, target); err != nil {
		t.Fatalf("start %s %s: %v", action, target, err)
	}
	if _, err := f.svc.ConfirmOwnerChange(ctx, "tid-1", actorUID, lastCodeTo(t, f.sender, actorEmail)); err != nil {
		t.Fatalf("confirm %s %s: %v", action, target, err)
	}
}

// --- tests -------------------------------------------------------------

func TestCoOwner_PrimaryAddsAdmin(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")

	if f.invites.members["admin@example.com"].Role != "owner" {
		t.Fatal("label should be owner")
	}
	if !f.fga.HasRole("uid-admin", authz.RoleOwner, "tid-1") {
		t.Fatal("owner tuple missing")
	}
	if !f.hasEvent("owner.coowner_added") {
		t.Fatalf("audit: %v", f.events)
	}
	if len(f.sender.to("admin@example.com")) == 0 {
		t.Fatal("the new co-owner is emailed")
	}
	if len(f.notices) != 1 {
		t.Fatalf("bell notices: %v", f.notices)
	}
}

func TestCoOwner_AtMostThreeOwners(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin2@example.com")
	err := f.svc.StartOwnerChange(context.Background(), "tid-1", "uid-owner", "grant", "admin3@example.com")
	if appCode(err) != "too_many_owners" {
		t.Fatalf("fourth owner: got %v", err)
	}
}

func TestCoOwner_CapRecheckedOnConfirm(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	ctx := context.Background()
	if err := f.svc.StartOwnerChange(ctx, "tid-1", "uid-owner", "grant", "admin2@example.com"); err != nil {
		t.Fatal(err)
	}
	f.invites.members["admin3@example.com"].Role = "owner" // another request won the last slot
	_, err := f.svc.ConfirmOwnerChange(ctx, "tid-1", "uid-owner", lastCodeTo(t, f.sender, "owner@example.com"))
	if appCode(err) != "too_many_owners" {
		t.Fatalf("confirm past the cap: got %v", err)
	}
	if f.fga.HasRole("uid-admin2", authz.RoleOwner, "tid-1") {
		t.Fatal("no owner tuple when the cap refuses")
	}
}

func TestCoOwner_CoOwnerCanAdd_AdminCannot(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	f.change(t, "uid-admin", "admin@example.com", "grant", "admin2@example.com")
	if !f.fga.HasRole("uid-admin2", authz.RoleOwner, "tid-1") {
		t.Fatal("a co-owner can add a co-owner")
	}
	err := f.svc.StartOwnerChange(context.Background(), "tid-1", "uid-admin3", "grant", "admin3@example.com")
	if appCode(err) != "not_owner" {
		t.Fatalf("admin granting owner: got %v", err)
	}
}

func TestCoOwner_OnlyAdminsCanBecomeCoOwners(t *testing.T) {
	f := newCoOwnerFixture(t)
	err := f.svc.StartOwnerChange(context.Background(), "tid-1", "uid-owner", "grant", "staff@example.com")
	if appCode(err) != "target_not_admin" {
		t.Fatalf("staff to co-owner: got %v", err)
	}
}

func TestCoOwner_RemoveDemotesToAdmin(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	f.change(t, "uid-owner", "owner@example.com", "revoke", "admin@example.com")
	if f.invites.members["admin@example.com"].Role != "admin" {
		t.Fatal("label back to admin")
	}
	if f.fga.HasRole("uid-admin", authz.RoleOwner, "tid-1") || !f.fga.HasRole("uid-admin", authz.RoleAdmin, "tid-1") {
		t.Fatal("owner tuple removed, admin kept")
	}
	if !f.hasEvent("owner.coowner_removed") {
		t.Fatalf("audit: %v", f.events)
	}
}

func TestCoOwner_PrimaryCannotBeRemoved(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	err := f.svc.StartOwnerChange(context.Background(), "tid-1", "uid-admin", "revoke", "owner@example.com")
	if appCode(err) != "target_is_primary" {
		t.Fatalf("removing the primary: got %v", err)
	}
}

func TestCoOwner_CanStepDown(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	f.change(t, "uid-admin", "admin@example.com", "revoke", "admin@example.com")
	if f.fga.HasRole("uid-admin", authz.RoleOwner, "tid-1") {
		t.Fatal("stepping down removes the owner role")
	}
	if len(f.sender.to("owner@example.com")) < 2 { // code earlier + notice now
		t.Fatal("the other owners are told")
	}
}

func TestCoOwner_WrongCodesCancel(t *testing.T) {
	f := newCoOwnerFixture(t)
	ctx := context.Background()
	if err := f.svc.StartOwnerChange(ctx, "tid-1", "uid-owner", "grant", "admin@example.com"); err != nil {
		t.Fatal(err)
	}
	var err error
	for i := 0; i < transferMaxAttempts; i++ {
		_, err = f.svc.ConfirmOwnerChange(ctx, "tid-1", "uid-owner", "000000x")
	}
	if appCode(err) != "too_many_attempts" {
		t.Fatalf("after %d wrong codes: got %v", transferMaxAttempts, err)
	}
	if _, err := f.svc.ConfirmOwnerChange(ctx, "tid-1", "uid-owner", lastCodeTo(t, f.sender, "owner@example.com")); appCode(err) != "no_owner_change" {
		t.Fatalf("the right code after cancel: got %v", err)
	}
	if f.fga.HasRole("uid-admin", authz.RoleOwner, "tid-1") {
		t.Fatal("nothing granted")
	}
}

func TestCoOwner_ExpiredCode(t *testing.T) {
	f := newCoOwnerFixture(t)
	ctx := context.Background()
	if err := f.svc.StartOwnerChange(ctx, "tid-1", "uid-owner", "grant", "admin@example.com"); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(transferCodeTTL + time.Second)
	if _, err := f.svc.ConfirmOwnerChange(ctx, "tid-1", "uid-owner", lastCodeTo(t, f.sender, "owner@example.com")); appCode(err) != "code_expired" {
		t.Fatalf("expired: got %v", err)
	}
}

func TestCoOwner_RoleChangeCannotTouchCoOwner(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	_, err := f.svc.UpdateMemberRole(context.Background(), UpdateMemberRoleInput{
		TenantID: "tid-1", TargetEmail: "admin@example.com", NewRole: "staff", ActorUID: "uid-owner",
	})
	if appCode(err) != "target_is_coowner" {
		t.Fatalf("role change on a co-owner: got %v", err)
	}
}

var _ = gorm.ErrRecordNotFound

// Removing a co-owner from the team would skip the owner grant; they must
// be removed as a co-owner first.
func TestCoOwner_RemoveFromTeamRefused(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	err := f.svc.RemoveMember(context.Background(), RemoveMemberInput{
		TenantID: "tid-1", TargetEmail: "admin@example.com", ActorUID: "uid-owner",
	})
	if appCode(err) != "target_is_coowner" {
		t.Fatalf("remove a co-owner: got %v", err)
	}
	if !f.fga.HasRole("uid-admin", authz.RoleOwner, "tid-1") || f.invites.removed["admin@example.com"] {
		t.Fatal("nothing changes")
	}
}

func TestCoOwnerHandler_Statuses(t *testing.T) {
	f := newCoOwnerFixture(t)
	r := transferRouter(&acceptFixture{transferFixture: f})
	const p = "/internal/tenants/tid-1/coowners"

	if w := call(r, "POST", p, `{"uid":"uid-admin","email":"admin2@example.com","action":"grant"}`); w.Code != 403 || errCode(t, w) != "not_owner" {
		t.Fatalf("admin start: %d %s", w.Code, w.Body)
	}
	if w := call(r, "POST", p, `{"uid":"uid-owner","email":"admin@example.com","action":"promote"}`); w.Code != 400 {
		t.Fatalf("bad action: %d", w.Code)
	}
	if w := call(r, "POST", p, `{"uid":"uid-owner","email":"admin@example.com","action":"grant"}`); w.Code != 202 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	if w := call(r, "POST", p+"/confirm", `{"uid":"uid-owner","code":"000000x"}`); w.Code != 422 || errCode(t, w) != "code_invalid" {
		t.Fatalf("wrong code: %d %s", w.Code, w.Body)
	}
	code := lastCodeTo(t, f.sender, "owner@example.com")
	if w := call(r, "POST", p+"/confirm", `{"uid":"uid-admin","code":"`+code+`"}`); w.Code != 403 {
		t.Fatalf("someone else's code by a non-owner: %d", w.Code)
	}
	w := call(r, "POST", p+"/confirm", `{"uid":"uid-owner","code":"`+code+`"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"action":"grant"`) || strings.Contains(w.Body.String(), "$2a$") {
		t.Fatalf("confirm: %d %s", w.Code, w.Body)
	}
}

// Transfer moves billing, which stays with the main owner: a co-owner
// can't start one.
func TestCoOwner_CannotStartTransfer(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	_, err := f.svc.StartTransfer(context.Background(), "tid-1", "uid-admin", "admin2@example.com")
	if appCode(err) != "not_primary_owner" {
		t.Fatalf("co-owner starting a transfer: got %v", err)
	}
}

// failEmailOwnerWrites fails WriteOwnership for email keys, so a grant on
// the two-key path writes the uid and then fails.
type failEmailOwnerWrites struct{ *authz.FakeClient }

func (f failEmailOwnerWrites) WriteOwnership(ctx context.Context, userID, tenantID string) error {
	if strings.Contains(userID, "@") {
		return apperrors.New(500, "fga_down", "fga down")
	}
	return f.FakeClient.WriteOwnership(ctx, userID, tenantID)
}

// Review finding 1: a half-written grant must not leave the owner role.
func TestCoOwner_FailedGrantLeavesNoOwnerRole(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.svc.fga = failEmailOwnerWrites{f.fga}
	f.svc.provisioner = &fakeProvisioner{t: t}
	ctx := context.Background()
	if err := f.svc.StartOwnerChange(ctx, "tid-1", "uid-owner", "grant", "admin@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ConfirmOwnerChange(ctx, "tid-1", "uid-owner", lastCodeTo(t, f.sender, "owner@example.com")); err == nil {
		t.Fatal("grant should fail")
	}
	if f.fga.HasRole("uid-admin", authz.RoleOwner, "tid-1") {
		t.Fatal("owner role left under the uid")
	}
	if f.invites.members["admin@example.com"].Role != "admin" {
		t.Fatal("label rolled back")
	}
}

// Review finding 2: a grant that lands between the remove's read and its
// write must not survive the remove (or a role change).
func TestCoOwner_RemoveAndRoleChangeClearStrayOwnerRole(t *testing.T) {
	ctx := context.Background()
	for _, op := range []string{"remove", "role"} {
		f := newCoOwnerFixture(t)
		// As if a grant wrote the owner role after the label was read.
		if err := f.fga.WriteOwnership(ctx, "uid-admin", "tid-1"); err != nil {
			t.Fatal(err)
		}
		var err error
		if op == "remove" {
			err = f.svc.RemoveMember(ctx, RemoveMemberInput{TenantID: "tid-1", TargetEmail: "admin@example.com", ActorUID: "uid-owner"})
		} else {
			_, err = f.svc.UpdateMemberRole(ctx, UpdateMemberRoleInput{TenantID: "tid-1", TargetEmail: "admin@example.com", NewRole: "staff", ActorUID: "uid-owner"})
		}
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if f.fga.HasRole("uid-admin", authz.RoleOwner, "tid-1") {
			t.Fatalf("%s left the owner role", op)
		}
	}
}

// Review finding 3: a revoke started before the target became the main
// owner must not strip them.
func TestCoOwner_RevokeRefusedOnceTargetIsPrimary(t *testing.T) {
	f := newCoOwnerFixture(t)
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin@example.com")
	f.change(t, "uid-owner", "owner@example.com", "grant", "admin2@example.com")
	ctx := context.Background()
	if err := f.svc.StartOwnerChange(ctx, "tid-1", "uid-admin2", "revoke", "admin@example.com"); err != nil {
		t.Fatal(err)
	}
	f.tenants.t.OwnerUserID, f.tenants.t.OwnerEmail = "uid-admin", "admin@example.com" // transfer accepted meanwhile
	_, err := f.svc.ConfirmOwnerChange(ctx, "tid-1", "uid-admin2", lastCodeTo(t, f.sender, "admin2@example.com"))
	if appCode(err) != "target_is_primary" {
		t.Fatalf("revoke of the new main owner: got %v", err)
	}
	if !f.fga.HasRole("uid-admin", authz.RoleOwner, "tid-1") {
		t.Fatal("the new main owner keeps the owner role")
	}
}
