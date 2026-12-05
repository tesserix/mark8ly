//go:build integration

package identity

import (
	"context"
	"testing"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func TestSQLIdentities(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "public.auth_identities")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	s := sqlIdentities{db}

	if id, err := s.userIDByEmail(ctx, "pool", "a@example.com"); err != nil || id != "" {
		t.Fatalf("empty table: %q, %v", id, err)
	}
	if err := s.insert(ctx, "sub-a", "pool", "u-a", "A@Example.com"); err != nil {
		t.Fatal(err)
	}
	// Same email in the same pool under another sub: the first mapping stays.
	if err := s.insert(ctx, "sub-b", "pool", "u-b", "a@example.com"); err != nil {
		t.Fatal(err)
	}
	// Same email in the other pool is a separate account.
	if err := s.insert(ctx, "sub-c", "other", "u-c", "a@example.com"); err != nil {
		t.Fatal(err)
	}
	if id, err := s.userIDByEmail(ctx, "pool", "a@EXAMPLE.com"); err != nil || id != "u-a" {
		t.Fatalf("userIDByEmail = %q, %v", id, err)
	}
	if id, email, err := s.userBySub(ctx, "pool", "sub-a"); err != nil || id != "u-a" || email != "A@Example.com" {
		t.Fatalf("userBySub = %q, %q, %v", id, email, err)
	}
	if id, _, err := s.userBySub(ctx, "other", "sub-a"); err != nil || id != "" {
		t.Fatalf("userBySub in the other pool = %q, %v", id, err)
	}
	if sub, err := s.subByUserID(ctx, "pool", "u-a"); err != nil || sub != "sub-a" {
		t.Fatalf("subByUserID = %q, %v", sub, err)
	}
	if err := s.delete(ctx, "sub-a"); err != nil {
		t.Fatal(err)
	}
	if id, _ := s.userIDByEmail(ctx, "pool", "a@example.com"); id != "" {
		t.Fatalf("after delete: %q", id)
	}
	if id, _ := s.userIDByEmail(ctx, "other", "a@example.com"); id != "u-c" {
		t.Fatalf("other pool: %q", id)
	}
}
