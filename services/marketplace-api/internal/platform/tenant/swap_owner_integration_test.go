//go:build integration

package tenant

import (
	"context"
	"errors"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/platform/pkg/testdb"
)

func TestIntegration_SwapOwner(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewRepository(tx)
	var id string
	if err := tx.Raw(`INSERT INTO tenants (name, owner_user_id, owner_email, status)
		VALUES ('Swap Co', 'uid-old', 'old@test.local', 'active') RETURNING id`).Row().Scan(&id); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if err := repo.SwapOwner(ctx, tx, id, "uid-someone-else", "uid-new", "new@test.local"); !errors.Is(err, ErrOwnerChanged) {
		t.Fatalf("stale from-owner: err = %v, want ErrOwnerChanged", err)
	}
	if err := repo.SwapOwner(ctx, tx, id, "uid-old", "uid-new", "New@Test.local"); err != nil {
		t.Fatalf("swap: %v", err)
	}
	var uid, email string
	tx.Raw(`SELECT owner_user_id, owner_email FROM tenants WHERE id = ?`, id).Row().Scan(&uid, &email)
	if uid != "uid-new" || email != "new@test.local" {
		t.Fatalf("owner = %s %s; want uid-new new@test.local", uid, email)
	}
}
