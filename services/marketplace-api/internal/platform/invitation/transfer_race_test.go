package invitation

import (
	"context"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/platform/authz"
)

// These stand in for a second request that changes the transfer between
// this request's read and its write (review finding I2).

func TestConfirmTransfer_LosesToConcurrentCancel(t *testing.T) {
	f := newTransferFixture(t)
	trID, code := startedTransfer(t, f)
	f.repo.afterRead = func(row *OwnershipTransfer) { row.Status = TransferCancelled }
	before := len(f.sender.to(adminEmail))
	_, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-owner", code)
	if appCode(err) != "no_transfer" {
		t.Fatalf("err = %v, want no_transfer", err)
	}
	if got := f.repo.get(trID).Status; got != TransferCancelled {
		t.Fatalf("status = %s; the cancel was undone", got)
	}
	if len(f.sender.to(adminEmail)) != before {
		t.Fatal("accept link emailed for a cancelled transfer")
	}
}

func TestConfirmTransfer_CountsAttemptsFromTheRowNotTheRead(t *testing.T) {
	f := newTransferFixture(t)
	trID, code := startedTransfer(t, f)
	// Four wrong guesses landed concurrently after this request read the row.
	f.repo.afterRead = func(row *OwnershipTransfer) { row.CodeAttempts = transferMaxAttempts - 1 }
	_, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-owner", wrongCode(code))
	if appCode(err) != "too_many_attempts" {
		t.Fatalf("err = %v, want too_many_attempts", err)
	}
	if got := f.repo.get(trID).Status; got != TransferCancelled {
		t.Fatalf("status = %s, want cancelled", got)
	}
}

func TestConfirmTransfer_RefusesBeyondTheCapEvenWithTheRightCode(t *testing.T) {
	f := newTransferFixture(t)
	_, code := startedTransfer(t, f)
	f.repo.afterRead = func(row *OwnershipTransfer) { row.CodeAttempts = transferMaxAttempts }
	if _, err := f.svc.ConfirmTransfer(context.Background(), tid, "uid-owner", code); appCode(err) != "too_many_attempts" {
		t.Fatalf("err = %v, want too_many_attempts", err)
	}
}

func TestCancelTransfer_DoesNotOverwriteAnAcceptedTransfer(t *testing.T) {
	f := newAcceptFixture(t)
	f.pendingToken(t)
	tr, _ := f.repo.Active(context.Background(), tid)
	trID := tr.ID
	f.repo.afterRead = func(row *OwnershipTransfer) { row.Status = TransferAccepted }
	before := len(f.sender.to(adminEmail))
	if err := f.svc.CancelTransfer(context.Background(), tid, "uid-owner"); appCode(err) != "no_transfer" {
		t.Fatalf("err = %v, want no_transfer", err)
	}
	if got := f.repo.get(trID).Status; got != TransferAccepted {
		t.Fatalf("status = %s; a completed swap now reads cancelled", got)
	}
	if len(f.sender.to(adminEmail)) != before {
		t.Fatal("new owner told the transfer was cancelled")
	}
}

// M2: the recipient must still be a tenant-wide admin when they accept.
func TestAcceptTransfer_RefusesRecipientNoLongerAdmin(t *testing.T) {
	f := newAcceptFixture(t)
	tok := f.pendingToken(t)
	ctx := context.Background()
	_ = f.fga.DeleteTuple(ctx, "uid-admin", string(authz.RoleAdmin), tid)
	_ = f.fga.WriteRole(ctx, "uid-admin", authz.RoleStaff, tid)
	if err := f.svc.AcceptTransfer(ctx, tid, tok, "uid-admin"); appCode(err) != "target_not_admin" {
		t.Fatalf("err = %v, want target_not_admin", err)
	}
	if len(f.tenants.swapped) != 0 {
		t.Fatal("owner swapped to a demoted admin")
	}
}

// I1: a late redelivery must not hand owner back to someone who has since
// passed the store on.
func TestOwnerTransferredHandler_SkipsWhenOwnerHasMovedOn(t *testing.T) {
	fga := authz.NewFake()
	ctx := context.Background()
	_ = fga.WriteOwnership(ctx, "uid-c", tid)
	_ = fga.WriteRole(ctx, "uid-b", authz.RoleAdmin, tid)
	b := &fakeBilling{}
	h := NewOwnerTransferredHandler(fga, b, false, ownerIs("uid-c"))
	raw := payloadJSON(t, ownerTransferredPayload{TenantID: tid, FromUserID: "uid-a", FromEmail: "a@x.io", ToUserID: "uid-b", ToEmail: "b@x.io"})
	if err := h(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if r, _ := fga.GetRole(ctx, "uid-b", tid); r != authz.RoleAdmin {
		t.Fatalf("uid-b role = %s, want admin", r)
	}
	if len(b.calls) != 0 {
		t.Fatal("billing email moved back to a former owner")
	}
}
