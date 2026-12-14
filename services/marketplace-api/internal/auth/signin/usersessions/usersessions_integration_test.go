//go:build integration

package usersessions_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/auth/signin/deviceguard"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usersessions"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// The session registry against the real user_sessions table: create, list,
// revoke scoped to the owner, revoke-all, and the device history
// deviceguard reads from the same rows.
func TestRegistryAgainstUserSessions(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "public.user_sessions")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	repo := usersessions.NewRepository(db)
	devices := deviceguard.NewSessionStore(db)
	fp := deviceguard.Fingerprint("Mozilla/5.0")

	if seen, err := devices.HasSeen(ctx, "u-1", fp); err != nil || seen {
		t.Fatalf("empty history: %v, %v", seen, err)
	}
	a, err := repo.Create(ctx, usersessions.CreateParams{UserID: "u-1", TenantID: "t-1", Device: "Mac", IPAddress: "203.0.113.7", UserAgent: "Mozilla/5.0", Fingerprint: fp})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, usersessions.CreateParams{UserID: "u-1", TenantID: "t-1", Device: "iPhone"}); err != nil {
		t.Fatal(err)
	}
	other, err := repo.Create(ctx, usersessions.CreateParams{UserID: "u-2", TenantID: "t-1"})
	if err != nil {
		t.Fatal(err)
	}

	if seen, err := devices.HasSeen(ctx, "u-1", fp); err != nil || !seen {
		t.Fatalf("after login: %v, %v", seen, err)
	}
	if seen, _ := devices.HasSeen(ctx, "u-2", fp); seen {
		t.Fatal("device history leaked across users")
	}

	rows, err := repo.ListForUser(ctx, "u-1")
	if err != nil || len(rows) != 2 {
		t.Fatalf("list: %d rows, %v", len(rows), err)
	}
	if err := repo.Revoke(ctx, other, "u-1"); !errors.Is(err, usersessions.ErrNotOwned) {
		t.Fatalf("revoking another user's session: %v, want ErrNotOwned", err)
	}
	if err := repo.Revoke(ctx, a, "u-1"); err != nil {
		t.Fatal(err)
	}
	if rows, _ := repo.ListForUser(ctx, "u-1"); len(rows) != 1 {
		t.Fatalf("after revoke: %d rows, want 1", len(rows))
	}
	if err := repo.RevokeAllForUser(ctx, "u-1"); err != nil {
		t.Fatal(err)
	}
	if rows, _ := repo.ListForUser(ctx, "u-1"); len(rows) != 0 {
		t.Fatalf("after revoke-all: %d rows", len(rows))
	}
	if rows, _ := repo.ListForUser(ctx, "u-2"); len(rows) != 1 {
		t.Fatal("revoke-all touched another user")
	}
}

// Removing a passkey ends the sessions it started and no others.
func TestRevokeByPasskeyOnlyThatPasskey(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "public.user_sessions", "public.passkeys")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	repo := usersessions.NewRepository(db)
	// The passkey row is still there: only the revocation ends these sessions.
	var passkey string
	if err := db.QueryRowContext(ctx, `INSERT INTO public.passkeys (user_id, credential_id, public_key, name) VALUES ('u-1', 'cred-1', 'pk', 'Mac') RETURNING id`).Scan(&passkey); err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, p := range []string{passkey, passkey, ""} {
		id, err := repo.Create(ctx, usersessions.CreateParams{UserID: "u-1", TenantID: "t-1", PasskeyID: p})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	// Another user's session from the same passkey id must survive.
	other, err := repo.Create(ctx, usersessions.CreateParams{UserID: "u-2", TenantID: "t-1", PasskeyID: passkey})
	if err != nil {
		t.Fatal(err)
	}

	n, err := repo.RevokeByPasskey(ctx, "u-1", passkey)
	if err != nil || n != 2 {
		t.Fatalf("RevokeByPasskey = %d, %v; want 2", n, err)
	}
	for i, want := range []bool{false, false, true} {
		if ok, _ := repo.IsActive(ctx, ids[i], "u-1"); ok != want {
			t.Errorf("session %d active = %v, want %v", i, ok, want)
		}
	}
	if ok, _ := repo.IsActive(ctx, other, "u-2"); !ok {
		t.Error("revoked another user's session")
	}
}

// CreatedAt answers only for the owner of the row.
func TestCreatedAtOwnerOnly(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "public.user_sessions")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	repo := usersessions.NewRepository(db)
	before := time.Now().Add(-time.Minute)
	id, err := repo.Create(ctx, usersessions.CreateParams{UserID: "u-1", TenantID: "t-1"})
	if err != nil {
		t.Fatal(err)
	}

	at, err := repo.CreatedAt(ctx, id, "u-1")
	if err != nil {
		t.Fatal(err)
	}
	if at.Before(before) || at.After(time.Now().Add(time.Minute)) {
		t.Errorf("CreatedAt = %v, not around now", at)
	}
	if _, err := repo.CreatedAt(ctx, id, "u-2"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("other user: err = %v, want sql.ErrNoRows", err)
	}
}

// A passkey sign-in that finishes while its passkey is being removed leaves a
// row naming a passkey that no longer exists: that row is not a live session.
func TestSessionOfRemovedPasskeyIsNotActive(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "public.user_sessions", "public.passkeys")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	repo := usersessions.NewRepository(db)
	var live string
	if err := db.QueryRowContext(ctx, `INSERT INTO public.passkeys (user_id, credential_id, public_key, name) VALUES ('u-1', 'cred-live', 'pk', 'Mac') RETURNING id`).Scan(&live); err != nil {
		t.Fatal(err)
	}
	const gone = "6f1c2b0e-4a1d-4c35-9b0a-2d7c1e5f8a90"

	orphan, err := repo.Create(ctx, usersessions.CreateParams{UserID: "u-1", TenantID: "t-1", PasskeyID: gone})
	if err != nil {
		t.Fatal(err)
	}
	withKey, err := repo.Create(ctx, usersessions.CreateParams{UserID: "u-1", TenantID: "t-1", PasskeyID: live})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := repo.Create(ctx, usersessions.CreateParams{UserID: "u-1", TenantID: "t-1"})
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := repo.IsActive(ctx, orphan, "u-1"); err != nil || ok {
		t.Errorf("orphan IsActive = %v, %v; want false", ok, err)
	}
	if _, err := repo.CreatedAt(ctx, orphan, "u-1"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("orphan CreatedAt err = %v, want sql.ErrNoRows", err)
	}
	for _, id := range []string{withKey, plain} {
		if ok, err := repo.IsActive(ctx, id, "u-1"); err != nil || !ok {
			t.Errorf("%s IsActive = %v, %v; want true", id, ok, err)
		}
		if _, err := repo.CreatedAt(ctx, id, "u-1"); err != nil {
			t.Errorf("%s CreatedAt: %v", id, err)
		}
	}
}
