//go:build integration

package invitation

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/platform/pkg/testdb"
)

// Every role the API accepts must also fit the table's CHECK constraint.
// cashier (#1104) was allowed in Go but not in the database, so every
// cashier invitation failed with a 500 on insert.
func TestIntegration_Create_EveryAllowedTenantRole(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewRepository(tx)
	var tenantID string
	if err := tx.Raw(`INSERT INTO tenants (name, owner_user_id, owner_email, status)
		VALUES ('Invite Co', 'uid-owner', 'owner@test.local', 'active') RETURNING id`).Row().Scan(&tenantID); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	for _, role := range []string{"admin", "staff", "viewer", "cashier"} {
		if !isAllowedTenantRole(role) {
			t.Fatalf("%s is no longer an allowed role; update this test", role)
		}
		inv := &Invitation{
			TenantID: tenantID, Email: role + "@test.local", Role: role,
			TokenHash: uuid.NewString()[:32] + uuid.NewString()[:32], ExpiresAt: time.Now().Add(72 * time.Hour),
			Status: "pending", InvitedByUserID: "uid-owner",
		}
		if err := repo.Create(context.Background(), inv); err != nil {
			t.Errorf("create %s invitation: %v", role, err)
		}
	}
}

// MarkRemovedByEmail hides every accepted row for the email (case-insensitive)
// and leaves other members and pending invitations alone.
func TestIntegration_MarkRemovedByEmail(t *testing.T) {
	tx := testdb.NewTx(t)
	repo := NewRepository(tx)
	ctx := context.Background()
	var tenantID string
	if err := tx.Raw(`INSERT INTO tenants (name, owner_user_id, owner_email, status)
		VALUES ('Remove Co', 'uid-owner', 'owner@test.local', 'active') RETURNING id`).Row().Scan(&tenantID); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	add := func(email, status string) {
		inv := &Invitation{
			TenantID: tenantID, Email: email, Role: "staff",
			TokenHash: uuid.NewString()[:32] + uuid.NewString()[:32], ExpiresAt: time.Now().Add(72 * time.Hour),
			Status: status, InvitedByUserID: "uid-owner",
		}
		if err := repo.Create(ctx, inv); err != nil {
			t.Fatalf("create %s: %v", email, err)
		}
	}
	add("gone@test.local", StatusAccepted)
	add("gone@test.local", StatusAccepted) // re-invited earlier
	add("stays@test.local", StatusAccepted)
	add("invited@test.local", StatusPending)

	if err := repo.MarkRemovedByEmail(ctx, tenantID, "Gone@Test.local"); err != nil {
		t.Fatal(err)
	}
	accepted, err := repo.ListAcceptedByTenant(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(accepted) != 1 || accepted[0].Email != "stays@test.local" {
		t.Fatalf("accepted after removal = %+v", accepted)
	}
	if pending, _ := repo.ListPendingByTenant(ctx, tenantID); len(pending) != 1 {
		t.Fatalf("pending invitations = %d, want 1", len(pending))
	}
}
