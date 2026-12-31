package invitation

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/tenant"
)

type fakeBilling struct {
	calls []string
	err   error
}

func (b *fakeBilling) UpdateBillingEmail(_ context.Context, tenantID, email string) error {
	b.calls = append(b.calls, tenantID+"|"+email)
	return b.err
}

type outboxRow struct {
	kind    string
	payload any
}

// acceptFixture extends the transfer fixture with the accept-side seams.
type acceptFixture struct {
	*transferFixture
	outbox  []outboxRow
	billing *fakeBilling
	upserts []string
}

func newAcceptFixture(t *testing.T) *acceptFixture {
	f := &acceptFixture{transferFixture: newTransferFixture(t), billing: &fakeBilling{}}
	f.svc.runInTx = func(ctx context.Context, fn func(tx *gorm.DB) error) error { return fn(nil) }
	f.svc.transferOutbox = func(_ *gorm.DB, kind string, payload any, _ time.Duration) error {
		f.outbox = append(f.outbox, outboxRow{kind, payload})
		return nil
	}
	f.svc.ownerTransferred = NewOwnerTransferredHandler(f.fga, f.billing, false, OwnerOf(f.tenants))
	f.svc.upsertAdminRow = func(_ context.Context, _ *gorm.DB, tenantID, email, uid, invitedBy, role string) error {
		f.upserts = append(f.upserts, email+"|"+uid+"|"+role)
		return nil
	}
	return f
}

// pendingToken drives start + confirm and returns the accept token.
func (f *acceptFixture) pendingToken(t *testing.T) string {
	t.Helper()
	_, code := startedTransfer(t, f.transferFixture)
	if _, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-owner", code); err != nil {
		t.Fatal(err)
	}
	msgs := f.sender.to(adminEmail)
	m := tokenInURL.FindStringSubmatch(msgs[len(msgs)-1].TextBody)
	if m == nil {
		t.Fatal("no token")
	}
	return m[1]
}

func TestVerifyTransfer_ShowsStoreAndSender(t *testing.T) {
	f := newAcceptFixture(t)
	tok := f.pendingToken(t)
	v, err := f.svc.VerifyTransfer(context.Background(), tid, tok)
	if err != nil {
		t.Fatal(err)
	}
	if v.StoreName != "Bondi" || v.FromEmail != ownerEmail || v.ToEmail != adminEmail || v.ExpiresAt.IsZero() {
		t.Fatalf("verify = %+v", v)
	}
}

func TestAcceptTransfer_WrongUserRefused(t *testing.T) {
	f := newAcceptFixture(t)
	tok := f.pendingToken(t)
	for _, uid := range []string{"uid-staff", "uid-owner"} {
		if err := f.svc.AcceptTransfer(context.Background(), tid, tok, uid); appCode(err) != "transfer_not_for_you" {
			t.Fatalf("%s: err = %v, want transfer_not_for_you", uid, err)
		}
	}
	if f.tenants.t.OwnerUserID != "uid-owner" || len(f.outbox) != 0 {
		t.Fatal("something changed on a refused accept")
	}
}

func TestAcceptTransfer_Expired(t *testing.T) {
	f := newAcceptFixture(t)
	tok := f.pendingToken(t)
	f.now = f.now.Add(7*24*time.Hour + time.Second)
	if err := f.svc.AcceptTransfer(context.Background(), tid, tok, "uid-admin"); appCode(err) != "transfer_expired" {
		t.Fatalf("err = %v, want transfer_expired", err)
	}
	if !f.hasEvent("ownership.transfer_expired") || f.tenants.t.OwnerUserID != "uid-owner" {
		t.Fatal("expired accept changed the owner or did not audit")
	}
}

func TestAcceptTransfer_DoubleAccept(t *testing.T) {
	f := newAcceptFixture(t)
	tok := f.pendingToken(t)
	if err := f.svc.AcceptTransfer(context.Background(), tid, tok, "uid-admin"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.AcceptTransfer(context.Background(), tid, tok, "uid-admin"); appCode(err) != "no_transfer" {
		t.Fatalf("second accept: err = %v, want no_transfer", err)
	}
	if len(f.outbox) != 1 {
		t.Fatalf("outbox rows = %d, want 1", len(f.outbox))
	}
}

func TestAcceptTransfer_OwnerChangedMeanwhile(t *testing.T) {
	f := newAcceptFixture(t)
	tok := f.pendingToken(t)
	f.tenants.t.OwnerUserID = "uid-support-moved-it"
	if err := f.svc.AcceptTransfer(context.Background(), tid, tok, "uid-admin"); appCode(err) != "owner_changed" {
		t.Fatalf("err = %v, want owner_changed", err)
	}
	active, _ := f.repo.Active(context.Background(), tid)
	if active != nil {
		t.Fatal("transfer still active after the owner changed")
	}
	if len(f.outbox) != 0 {
		t.Fatal("outbox event written although nothing was swapped")
	}
}

func TestAcceptTransfer_CrossTenantTokenRefused(t *testing.T) {
	f := newAcceptFixture(t)
	tok := f.pendingToken(t)
	if err := f.svc.AcceptTransfer(context.Background(), "tid-other", tok, "uid-admin"); appCode(err) != "no_transfer" {
		t.Fatalf("err = %v, want no_transfer", err)
	}
	if _, err := f.svc.VerifyTransfer(context.Background(), "tid-other", tok); appCode(err) != "no_transfer" {
		t.Fatalf("verify: err = %v, want no_transfer", err)
	}
}

func TestAcceptTransfer_SwapsOwnerAndEnqueuesOneEvent(t *testing.T) {
	f := newAcceptFixture(t)
	tok := f.pendingToken(t)
	if err := f.svc.AcceptTransfer(context.Background(), tid, tok, "uid-admin"); err != nil {
		t.Fatal(err)
	}
	if f.tenants.t.OwnerUserID != "uid-admin" || f.tenants.t.OwnerEmail != adminEmail {
		t.Fatalf("owner = %s %s", f.tenants.t.OwnerUserID, f.tenants.t.OwnerEmail)
	}
	if len(f.outbox) != 1 || f.outbox[0].kind != OwnerTransferredOutboxKind {
		t.Fatalf("outbox = %+v", f.outbox)
	}
	if len(f.upserts) != 1 || f.upserts[0] != ownerEmail+"|uid-owner|admin" {
		t.Fatalf("old owner admin row = %v", f.upserts)
	}
	// The inline run of the handler already swapped the roles.
	if r, _ := f.fga.GetRole(context.Background(), "uid-admin", tid); r != authz.RoleOwner {
		t.Fatalf("new owner role = %s", r)
	}
	if r, _ := f.fga.GetRole(context.Background(), "uid-owner", tid); r != authz.RoleAdmin {
		t.Fatalf("old owner role = %s", r)
	}
	if len(f.sender.to(ownerEmail)) < 2 || len(f.sender.to(adminEmail)) < 2 {
		t.Fatal("both people should get the done email")
	}
	if !f.hasEvent("ownership.transfer_accepted") {
		t.Fatal("no ownership.transfer_accepted audit event")
	}
	if len(f.billing.calls) != 1 || f.billing.calls[0] != tid+"|"+adminEmail {
		t.Fatalf("billing calls = %v", f.billing.calls)
	}
}

func TestAcceptTransfer_InlineHandlerFailureStillAccepts(t *testing.T) {
	f := newAcceptFixture(t)
	f.billing.err = errors.New("marketplace down")
	tok := f.pendingToken(t)
	if err := f.svc.AcceptTransfer(context.Background(), tid, tok, "uid-admin"); err != nil {
		t.Fatalf("accept failed although the swap committed: %v", err)
	}
	if f.tenants.t.OwnerUserID != "uid-admin" {
		t.Fatal("owner not swapped")
	}
}

func payloadJSON(t *testing.T, p any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestOwnerTransferredHandler_SwapsTuplesOnBothKeys(t *testing.T) {
	fga := authz.NewFake()
	ctx := context.Background()
	for _, k := range []string{"zid-old", "old@example.com"} {
		_ = fga.WriteOwnership(ctx, k, tid)
	}
	for _, k := range []string{"zid-new", "new@example.com"} {
		_ = fga.WriteRole(ctx, k, authz.RoleAdmin, tid)
	}
	h := NewOwnerTransferredHandler(fga, &fakeBilling{}, true, ownerIs("zid-new"))
	p := ownerTransferredPayload{TenantID: tid, FromUserID: "zid-old", FromEmail: "old@example.com", ToUserID: "zid-new", ToEmail: "new@example.com"}
	if err := h(ctx, payloadJSON(t, p)); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"zid-new", "new@example.com"} {
		if r, _ := fga.GetRole(ctx, k, tid); r != authz.RoleOwner {
			t.Errorf("%s role = %s, want owner", k, r)
		}
	}
	for _, k := range []string{"zid-old", "old@example.com"} {
		if r, _ := fga.GetRole(ctx, k, tid); r != authz.RoleAdmin {
			t.Errorf("%s role = %s, want admin (old owner tuple left behind?)", k, r)
		}
	}
}

func TestOwnerTransferredHandler_Idempotent(t *testing.T) {
	fga := authz.NewFake()
	ctx := context.Background()
	_ = fga.WriteOwnership(ctx, "uid-old", tid)
	_ = fga.WriteRole(ctx, "uid-new", authz.RoleAdmin, tid)
	b := &fakeBilling{}
	h := NewOwnerTransferredHandler(fga, b, false, ownerIs("uid-new"))
	raw := payloadJSON(t, ownerTransferredPayload{TenantID: tid, FromUserID: "uid-old", FromEmail: "old@example.com", ToUserID: "uid-new", ToEmail: "new@example.com"})
	for i := 0; i < 2; i++ {
		if err := h(ctx, raw); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	if r, _ := fga.GetRole(ctx, "uid-new", tid); r != authz.RoleOwner {
		t.Fatalf("new = %s", r)
	}
	if r, _ := fga.GetRole(ctx, "uid-old", tid); r != authz.RoleAdmin {
		t.Fatalf("old = %s", r)
	}
	if len(b.calls) != 2 {
		t.Fatalf("billing calls = %d", len(b.calls))
	}
	// The GIP path writes no email-keyed tuples.
	if fga.HasRole("old@example.com", authz.RoleAdmin, tid) || fga.HasRole("new@example.com", authz.RoleOwner, tid) {
		t.Fatal("email-keyed tuple written on the single-key path")
	}
}

func TestOwnerTransferredHandler_ReturnsErrorOnBillingFailure(t *testing.T) {
	h := NewOwnerTransferredHandler(authz.NewFake(), &fakeBilling{err: errors.New("down")}, false, ownerIs("b"))
	raw := payloadJSON(t, ownerTransferredPayload{TenantID: tid, FromUserID: "a", FromEmail: "a@x.io", ToUserID: "b", ToEmail: "b@x.io"})
	if err := h(context.Background(), raw); err == nil {
		t.Fatal("billing failure swallowed; the drainer would not retry")
	}
}

var _ = tenant.ErrOwnerChanged

func ownerIs(uid string) func(context.Context, string) (string, error) {
	return func(context.Context, string) (string, error) { return uid, nil }
}

// Transferring to a co-owner moves only the primary flag: the old primary
// stays a co-owner instead of dropping to admin (#1565).
func TestAcceptTransfer_ToCoOwner_OldPrimaryStaysCoOwner(t *testing.T) {
	f := newAcceptFixture(t)
	ctx := context.Background()
	f.invites.members[adminEmail].Role = "owner"
	if err := f.fga.WriteOwnership(ctx, "uid-admin", tid); err != nil {
		t.Fatal(err)
	}
	tok := f.pendingToken(t)
	if err := f.svc.AcceptTransfer(ctx, tid, tok, "uid-admin"); err != nil {
		t.Fatalf("accept by a co-owner: %v", err)
	}
	if len(f.upserts) != 1 || f.upserts[0] != ownerEmail+"|uid-owner|owner" {
		t.Fatalf("old primary row: %v", f.upserts)
	}
	if !f.fga.HasRole("uid-owner", authz.RoleOwner, tid) || !f.fga.HasRole("uid-admin", authz.RoleOwner, tid) {
		t.Fatal("both stay owners")
	}
	if f.fga.HasRole("uid-owner", authz.RoleAdmin, tid) {
		t.Fatal("the old primary is not demoted")
	}
	if f.tenants.t.OwnerUserID != "uid-admin" {
		t.Fatal("primary flag moved")
	}
}
