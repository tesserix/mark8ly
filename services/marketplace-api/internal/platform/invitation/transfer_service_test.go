package invitation

import (
	"context"
	"strings"
	"testing"
	"time"
)

const (
	tid        = "tid-1"
	ownerEmail = "owner@example.com"
	adminEmail = "admin@example.com"
)

func TestStartTransfer_RefusesNonOwner(t *testing.T) {
	for _, uid := range []string{"uid-admin", "uid-staff", "uid-nobody"} {
		f := newTransferFixture(t)
		_, err := f.svc.StartTransfer(context.Background(), tid, uid, adminEmail)
		if appCode(err) != "not_owner" {
			t.Errorf("%s: err = %v, want not_owner", uid, err)
		}
	}
}

func TestStartTransfer_RefusesNonAdminTarget(t *testing.T) {
	f := newTransferFixture(t)
	noUID := member(tid, "old@example.com", "admin", "")
	noUID.AcceptedByUserID = nil
	f.invites.members["old@example.com"] = noUID
	f.invites.members["store@example.com"] = func() *Invitation {
		m := member(tid, "store@example.com", "admin", "uid-store")
		s := "store-1"
		m.StoreID = &s
		return m
	}()
	for _, email := range []string{"staff@example.com", "stranger@example.com", "old@example.com", "store@example.com"} {
		_, err := f.svc.StartTransfer(context.Background(), tid, "uid-owner", email)
		if appCode(err) != "target_not_admin" {
			t.Errorf("%s: err = %v, want target_not_admin", email, err)
		}
	}
}

func TestStartTransfer_RefusesSelf(t *testing.T) {
	f := newTransferFixture(t)
	_, err := f.svc.StartTransfer(context.Background(), tid, "uid-owner", ownerEmail)
	if appCode(err) != "target_is_self" {
		t.Fatalf("err = %v, want target_is_self", err)
	}
}

func TestStartTransfer_RefusesTargetWhoOwnsAnotherStore(t *testing.T) {
	f := newTransferFixture(t)
	f.tenants.otherOwner[adminEmail] = true
	_, err := f.svc.StartTransfer(context.Background(), tid, "uid-owner", adminEmail)
	if appCode(err) != "target_owns_another_store" {
		t.Fatalf("err = %v, want target_owns_another_store", err)
	}
}

func TestStartTransfer_RefusesWhileActive(t *testing.T) {
	f := newTransferFixture(t)
	ctx := context.Background()
	if _, err := f.svc.StartTransfer(ctx, tid, "uid-owner", adminEmail); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.StartTransfer(ctx, tid, "uid-owner", adminEmail)
	if appCode(err) != "transfer_active" {
		t.Fatalf("err = %v, want transfer_active", err)
	}
}

func TestStartTransfer_EmailsOwnerACodeAndAudits(t *testing.T) {
	f := newTransferFixture(t)
	tr, err := f.svc.StartTransfer(context.Background(), tid, "uid-owner", "Admin@Example.com")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Status != TransferAwaitingCode || tr.ToUserID != "uid-admin" || tr.ToEmail != adminEmail ||
		tr.FromUserID != "uid-owner" || tr.FromEmail != ownerEmail {
		t.Fatalf("transfer = %+v", tr)
	}
	code := lastCodeTo(t, f.sender, ownerEmail)
	stored := f.repo.get(tr.ID)
	if stored.CodeHash == "" || strings.Contains(stored.CodeHash, code) {
		t.Fatal("code is not stored as a hash")
	}
	if !stored.CodeExpiresAt.Equal(f.now.Add(10 * time.Minute)) {
		t.Fatalf("code expiry = %v", stored.CodeExpiresAt)
	}
	if len(f.sender.to(adminEmail)) != 0 {
		t.Fatal("new owner was emailed before the owner confirmed")
	}
	if !f.hasEvent("ownership.transfer_requested") {
		t.Fatal("no ownership.transfer_requested audit event")
	}
}

func startedTransfer(t *testing.T, f *transferFixture) (string, string) {
	t.Helper()
	tr, err := f.svc.StartTransfer(context.Background(), tid, "uid-owner", adminEmail)
	if err != nil {
		t.Fatal(err)
	}
	return tr.ID, lastCodeTo(t, f.sender, ownerEmail)
}

func wrongCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

func TestConfirmTransfer_WrongCodeCountsAndCancelsOnFifth(t *testing.T) {
	f := newTransferFixture(t)
	id, code := startedTransfer(t, f)
	ctx := context.Background()
	for i := 1; i <= 4; i++ {
		if _, err := f.svc.ConfirmTransfer(ctx, tid, "uid-owner", wrongCode(code)); appCode(err) != "code_invalid" {
			t.Fatalf("attempt %d: err = %v, want code_invalid", i, err)
		}
	}
	if _, err := f.svc.ConfirmTransfer(ctx, tid, "uid-owner", wrongCode(code)); appCode(err) != "too_many_attempts" {
		t.Fatalf("5th attempt: want too_many_attempts")
	}
	if got := f.repo.get(id).Status; got != TransferCancelled {
		t.Fatalf("status = %s, want cancelled", got)
	}
	if _, err := f.svc.ConfirmTransfer(ctx, tid, "uid-owner", code); appCode(err) != "no_transfer" {
		t.Fatalf("right code after lockout: err = %v, want no_transfer", err)
	}
}

func TestConfirmTransfer_ExpiredCode(t *testing.T) {
	f := newTransferFixture(t)
	_, code := startedTransfer(t, f)
	f.now = f.now.Add(10*time.Minute + time.Second)
	if _, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-owner", code); appCode(err) != "code_expired" {
		t.Fatalf("err = %v, want code_expired", err)
	}
}

func TestConfirmTransfer_OwnerOnly(t *testing.T) {
	f := newTransferFixture(t)
	_, code := startedTransfer(t, f)
	if _, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-admin", code); appCode(err) != "not_owner" {
		t.Fatalf("err = %v, want not_owner", err)
	}
}

func TestConfirmTransfer_SendsInviteWith7DayExpiry(t *testing.T) {
	f := newTransferFixture(t)
	id, code := startedTransfer(t, f)
	tr, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-owner", code)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Status != TransferPending || tr.ExpiresAt == nil || !tr.ExpiresAt.Equal(f.now.Add(7*24*time.Hour)) {
		t.Fatalf("transfer = %+v", tr)
	}
	msgs := f.sender.to(adminEmail)
	if len(msgs) != 1 {
		t.Fatalf("emails to new owner = %d, want 1", len(msgs))
	}
	m := tokenInURL.FindStringSubmatch(msgs[0].TextBody)
	if m == nil {
		t.Fatal("invite has no accept link")
	}
	stored := f.repo.get(id)
	if stored.TokenHash == nil || *stored.TokenHash != hashToken(m[1]) {
		t.Fatal("stored token hash does not match the link")
	}
	if !f.hasEvent("ownership.transfer_confirmed") {
		t.Fatal("no ownership.transfer_confirmed audit event")
	}
	// The code cannot be replayed once used.
	if _, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-owner", code); appCode(err) != "no_transfer" {
		t.Fatalf("replayed code: err = %v, want no_transfer", err)
	}
}

func TestCancelTransfer_OwnerOnly(t *testing.T) {
	f := newTransferFixture(t)
	startedTransfer(t, f)
	if err := f.svc.CancelTransfer(context.Background(), tid, "uid-admin"); appCode(err) != "not_owner" {
		t.Fatalf("err = %v, want not_owner", err)
	}
	if err := f.svc.CancelTransfer(context.Background(), tid, "uid-owner"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.GetTransfer(context.Background(), tid); got != nil {
		t.Fatalf("transfer still active after cancel: %+v", got)
	}
	if !f.hasEvent("ownership.transfer_cancelled") {
		t.Fatal("no ownership.transfer_cancelled audit event")
	}
	if err := f.svc.CancelTransfer(context.Background(), tid, "uid-owner"); appCode(err) != "no_transfer" {
		t.Fatalf("second cancel: err = %v, want no_transfer", err)
	}
}

func TestCancelTransfer_PendingEmailsNewOwner(t *testing.T) {
	f := newTransferFixture(t)
	_, code := startedTransfer(t, f)
	if _, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-owner", code); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.CancelTransfer(context.Background(), tid, "uid-owner"); err != nil {
		t.Fatal(err)
	}
	if n := len(f.sender.to(adminEmail)); n != 2 {
		t.Fatalf("emails to new owner = %d, want invite + cancelled", n)
	}
}

func TestGetTransfer_LazilyExpires(t *testing.T) {
	f := newTransferFixture(t)
	id, code := startedTransfer(t, f)
	if _, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-owner", code); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(7*24*time.Hour + time.Second)
	got, err := f.svc.GetTransfer(context.Background(), tid)
	if err != nil || got != nil {
		t.Fatalf("GetTransfer = %+v, %v; want nil", got, err)
	}
	if f.repo.get(id).Status != TransferExpired {
		t.Fatal("expired transfer was not saved as expired")
	}
	if !f.hasEvent("ownership.transfer_expired") {
		t.Fatal("no ownership.transfer_expired audit event")
	}
}
