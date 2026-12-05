//go:build integration

package main

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func TestSQLMembers(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "tenant_members", "store_members")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	s := sqlMembers{db}

	owner, staff := "link-owner-"+uuid.NewString(), "link-staff-"+uuid.NewString()
	ownerEmail := "Owner-" + uuid.NewString() + "@Example.com"
	var tenantID string
	if err := db.QueryRow(`INSERT INTO platform.tenants (name, owner_user_id, owner_email) VALUES ('link-user test', $1, $2) RETURNING id`,
		owner, ownerEmail).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM platform.tenants WHERE id = $1`, tenantID) })
	mustExec(t, db, `INSERT INTO platform.invitations (tenant_id, email, role, token_hash, expires_at, invited_by_user_id, status, accepted_by_user_id)
		VALUES ($1, 'Staff@Example.com', 'staff', repeat('a', 64), now(), $2, 'accepted', $3)`, tenantID, owner, staff)

	if got, err := s.knownEmails(ctx, owner); err != nil || len(got) != 1 || got[0] != strings.ToLower(ownerEmail) {
		t.Fatalf("owner emails = %v, %v", got, err)
	}
	if got, err := s.knownEmails(ctx, staff); err != nil || len(got) != 1 || got[0] != "staff@example.com" {
		t.Fatalf("staff emails = %v, %v", got, err)
	}
	if got, err := s.knownEmails(ctx, "nobody"); err != nil || len(got) != 0 {
		t.Fatalf("unknown user emails = %v, %v", got, err)
	}

	other, store := uuid.NewString(), uuid.NewString()
	mustExec(t, db, `INSERT INTO tenant_members (tenant_id, user_id, role) VALUES
		($1, 'Staff@Example.com', 'staff'), ($1, $2, 'staff'), ($1, 'Staff@Example.com', 'cashier'), ($3, 'someone@example.com', 'owner')`,
		tenantID, staff, other)
	mustExec(t, db, `INSERT INTO store_members (store_id, user_id, role) VALUES ($1, 'staff@example.com', 'manager')`, store)

	for i, want := range []int64{3, 0} { // the second run proves it is idempotent
		n, err := s.rekey(ctx, []string{"STAFF@example.com"}, staff)
		if err != nil || n != want {
			t.Fatalf("rekey run %d = %d, %v; want %d", i, n, err, want)
		}
	}
	var rows []string
	r, err := db.Query(`SELECT user_id || ' ' || role FROM tenant_members WHERE tenant_id = $1
		UNION ALL SELECT user_id || ' ' || role FROM store_members WHERE store_id = $2 ORDER BY 1`, tenantID, store)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for r.Next() {
		var v string
		if err := r.Scan(&v); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, v)
	}
	want := []string{staff + " cashier", staff + " manager", staff + " staff"}
	if len(rows) != len(want) || rows[0] != want[0] || rows[1] != want[1] || rows[2] != want[2] {
		t.Fatalf("rows = %v, want %v", rows, want)
	}
	var untouched int
	if err := db.QueryRow(`SELECT count(*) FROM tenant_members WHERE user_id = 'someone@example.com'`).Scan(&untouched); err != nil || untouched != 1 {
		t.Fatalf("another user's email-keyed row: %d, %v", untouched, err)
	}
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}
