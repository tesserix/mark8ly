//go:build integration

package invitation

import (
	"context"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/platform/pkg/testdb"
)

// The real invitations table must accept the owner label a co-owner
// grant writes (#1565); the fake repository has no CHECK constraint.
func TestIntegration_SetOwnerLabel_GrantAndRevoke(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewRepository(tx)
	tid := seedTransferTenant(t, tx, "uid-owner", "owner@test.local")
	ctx := context.Background()
	if err := repo.UpsertAcceptedAdmin(ctx, tx, tid, "admin@test.local", "uid-admin", "uid-owner", "admin"); err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	if err := repo.SetOwnerLabel(ctx, tid, "admin@test.local", "admin", "owner", "owner@test.local", 2); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := repo.SetOwnerLabel(ctx, tid, "admin@test.local", "owner", "admin", "owner@test.local", 2); err != nil {
		t.Fatalf("revoke: %v", err)
	}
}
