//go:build integration

package invitation

import (
	"context"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/platform/pkg/testdb"
	"gorm.io/gorm"
)

func seedTransferTenant(t *testing.T, tx *gorm.DB, ownerUID, ownerEmail string) string {
	t.Helper()
	var id string
	if err := tx.Raw(`INSERT INTO tenants (name, owner_user_id, owner_email, status)
		VALUES ('Transfer Co', ?, ?, 'active') RETURNING id`, ownerUID, ownerEmail).Row().Scan(&id); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	return id
}

func newAwaitingTransfer(tenantID string) *OwnershipTransfer {
	return &OwnershipTransfer{
		TenantID: tenantID, FromUserID: "uid-owner", FromEmail: "owner@test.local",
		ToUserID: "uid-admin", ToEmail: "admin@test.local", Status: TransferAwaitingCode,
		CodeHash: "fakehash", CodeExpiresAt: time.Now().Add(10 * time.Minute),
	}
}

func TestIntegration_TransferRepo_OneActivePerTenant(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewTransferRepository(tx)
	tid := seedTransferTenant(t, tx, "uid-owner", "owner@test.local")
	ctx := context.Background()
	if err := repo.Create(ctx, newAwaitingTransfer(tid)); err != nil {
		t.Fatalf("first create: %v", err)
	}
	tx.Exec("SAVEPOINT sp")
	if err := repo.Create(ctx, newAwaitingTransfer(tid)); err == nil {
		t.Fatal("second active transfer for the same tenant was allowed")
	}
	tx.Exec("ROLLBACK TO SAVEPOINT sp")
}

func TestIntegration_TransferRepo_ActiveNoneIsNil(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewTransferRepository(tx)
	tid := seedTransferTenant(t, tx, "uid-owner", "owner@test.local")
	got, err := repo.Active(context.Background(), tid)
	if err != nil || got != nil {
		t.Fatalf("Active() = %v, %v; want nil, nil", got, err)
	}
}

func TestIntegration_TransferRepo_FinishedDoesNotBlockNew(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewTransferRepository(tx)
	tid := seedTransferTenant(t, tx, "uid-owner", "owner@test.local")
	ctx := context.Background()
	first := newAwaitingTransfer(tid)
	if err := repo.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	first.Status = TransferCancelled
	if err := repo.Save(ctx, nil, first, TransferAwaitingCode); err != nil {
		t.Fatal(err)
	}
	if err := repo.Create(ctx, newAwaitingTransfer(tid)); err != nil {
		t.Fatalf("new transfer after a cancelled one: %v", err)
	}
	got, err := repo.Active(ctx, tid)
	if err != nil || got == nil || got.ID == first.ID {
		t.Fatalf("Active() = %+v, %v; want the new transfer", got, err)
	}
}

func TestIntegration_TransferRepo_ByTokenHash(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewTransferRepository(tx)
	tid := seedTransferTenant(t, tx, "uid-owner", "owner@test.local")
	ctx := context.Background()
	tr := newAwaitingTransfer(tid)
	if err := repo.Create(ctx, tr); err != nil {
		t.Fatal(err)
	}
	h := "abcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcd"
	tr.Status, tr.TokenHash = TransferPending, &h
	if err := repo.Save(ctx, nil, tr, TransferAwaitingCode); err != nil {
		t.Fatal(err)
	}
	got, err := repo.ByTokenHash(ctx, h)
	if err != nil || got.ID != tr.ID {
		t.Fatalf("ByTokenHash = %+v, %v", got, err)
	}
	if _, err := repo.ByTokenHash(ctx, "nope"); err == nil {
		t.Fatal("unknown hash returned no error")
	}
}

func TestIntegration_TransferRepo_MarkAcceptedOnlyOnce(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewTransferRepository(tx)
	tid := seedTransferTenant(t, tx, "uid-owner", "owner@test.local")
	ctx := context.Background()
	tr := newAwaitingTransfer(tid)
	if err := repo.Create(ctx, tr); err != nil {
		t.Fatal(err)
	}
	if err := repo.MarkAccepted(ctx, tx, tr.ID, time.Now()); err == nil {
		t.Fatal("accepted a transfer that was still awaiting its code")
	}
	tr.Status = TransferPending
	if err := repo.Save(ctx, tx, tr, TransferAwaitingCode); err != nil {
		t.Fatal(err)
	}
	if err := repo.MarkAccepted(ctx, tx, tr.ID, time.Now()); err != nil {
		t.Fatalf("first accept: %v", err)
	}
	if err := repo.MarkAccepted(ctx, tx, tr.ID, time.Now()); err == nil {
		t.Fatal("second accept succeeded")
	}
}

func TestIntegration_UpsertAcceptedAdmin(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewRepository(tx)
	tid := seedTransferTenant(t, tx, "uid-new", "new@test.local")
	ctx := context.Background()

	// A founder has no row: one is created and lists as an accepted admin.
	if err := repo.UpsertAcceptedAdmin(ctx, tx, tid, "Old@Test.local", "uid-old", "uid-new", "admin"); err != nil {
		t.Fatal(err)
	}
	inv, err := repo.FindAcceptedByEmail(ctx, tid, "old@test.local")
	if err != nil || inv.Role != "admin" || inv.AcceptedByUserID == nil || *inv.AcceptedByUserID != "uid-old" {
		t.Fatalf("row = %+v, %v", inv, err)
	}
	// Running it again updates the same row rather than adding another.
	if err := repo.UpsertAcceptedAdmin(ctx, tx, tid, "old@test.local", "uid-old", "uid-new", "admin"); err != nil {
		t.Fatal(err)
	}
	rows, _ := repo.ListAcceptedByTenant(ctx, tid)
	if len(rows) != 1 {
		t.Fatalf("accepted rows = %d, want 1", len(rows))
	}
}

func TestIntegration_TransferRepo_SaveRefusesWhenStatusMoved(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewTransferRepository(tx)
	tid := seedTransferTenant(t, tx, "uid-owner", "owner@test.local")
	ctx := context.Background()
	tr := newAwaitingTransfer(tid)
	if err := repo.Create(ctx, tr); err != nil {
		t.Fatal(err)
	}
	cancel := *tr
	cancel.Status = TransferCancelled
	if err := repo.Save(ctx, nil, &cancel, TransferAwaitingCode); err != nil {
		t.Fatal(err)
	}
	tr.Status = TransferPending // a confirm that read before the cancel
	if err := repo.Save(ctx, nil, tr, TransferAwaitingCode); err == nil {
		t.Fatal("stale save overwrote a cancelled transfer")
	}
	if _, err := repo.Active(ctx, tid); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.Active(ctx, tid); got != nil {
		t.Fatalf("transfer active again: %+v", got)
	}
}

func TestIntegration_TransferRepo_BumpAttemptsCountsEach(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewTransferRepository(tx)
	tid := seedTransferTenant(t, tx, "uid-owner", "owner@test.local")
	ctx := context.Background()
	tr := newAwaitingTransfer(tid)
	if err := repo.Create(ctx, tr); err != nil {
		t.Fatal(err)
	}
	for want := 1; want <= 3; want++ {
		n, err := repo.BumpAttempts(ctx, tr.ID)
		if err != nil || n != want {
			t.Fatalf("bump %d = %d, %v", want, n, err)
		}
	}
	tr.Status = TransferCancelled
	if err := repo.Save(ctx, nil, tr, TransferAwaitingCode); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.BumpAttempts(ctx, tr.ID); err == nil {
		t.Fatal("counted an attempt on a cancelled transfer")
	}
}
