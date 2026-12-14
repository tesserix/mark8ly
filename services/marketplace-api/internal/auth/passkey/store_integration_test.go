//go:build integration

package passkey_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/auth/passkey"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func newStore(t *testing.T) *passkey.Store {
	t.Helper()
	gdb := testdb.NewDB(t, "public.passkeys", "public.passkey_challenges", "public.auth_identities")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	return passkey.NewStore(db)
}

func cred(user string, n int) passkey.Credential {
	return passkey.Credential{
		UserID: user, Name: fmt.Sprintf("key %d", n),
		CredentialID: []byte(fmt.Sprintf("%s-cred-%d", user, n)),
		PublicKey:    []byte("pk"), AAGUID: []byte("aaguid"), Transports: []string{"internal"},
	}
}

func TestAddRefusesEleventh(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	for i := 0; i < 10; i++ {
		if _, err := s.Add(ctx, cred("u-1", i)); err != nil {
			t.Fatalf("add %d: %v", i, err)
		}
	}
	if _, err := s.Add(ctx, cred("u-1", 10)); !errors.Is(err, passkey.ErrLimitReached) {
		t.Fatalf("11th add: %v, want ErrLimitReached", err)
	}
	if _, err := s.Add(ctx, cred("u-2", 0)); err != nil {
		t.Fatalf("other user is unaffected: %v", err)
	}
}

func TestRenameAndRemoveAreOwnerOnly(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	id, err := s.Add(ctx, cred("u-a", 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Rename(ctx, "u-b", id, "hijack"); !errors.Is(err, passkey.ErrNotFound) {
		t.Fatalf("rename: %v, want ErrNotFound", err)
	}
	if err := s.Remove(ctx, "u-b", id); !errors.Is(err, passkey.ErrNotFound) {
		t.Fatalf("remove: %v, want ErrNotFound", err)
	}
	rows, err := s.ListForUser(ctx, "u-a")
	if err != nil || len(rows) != 1 || rows[0].Name != "key 0" {
		t.Fatalf("A's row changed: %+v, %v", rows, err)
	}
	if err := s.Rename(ctx, "u-a", id, "mine"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(ctx, "u-a", id); err != nil {
		t.Fatal(err)
	}
}

func TestChallengeIsSingleUse(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	now := time.Now()
	id, err := s.PutChallenge(ctx, passkey.Challenge{Kind: "login", Origin: "https://x", SessionData: []byte(`{"a":1}`), ExpiresAt: now.Add(5 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.TakeChallenge(ctx, id, "login", now)
		}()
	}
	wg.Wait()
	ok, nf := 0, 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case errors.Is(e, passkey.ErrNotFound):
			nf++
		}
	}
	if ok != 1 || nf != 1 {
		t.Fatalf("got %v, want exactly one success and one ErrNotFound", errs)
	}
}

func TestExpiredChallengeRefused(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	now := time.Now()
	id, err := s.PutChallenge(ctx, passkey.Challenge{Kind: "register", UserID: "u-1", Origin: "https://x", SessionData: []byte(`{}`), ExpiresAt: now.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.TakeChallenge(ctx, id, "register", now.Add(2*time.Minute)); !errors.Is(err, passkey.ErrNotFound) {
		t.Fatalf("expired: %v, want ErrNotFound", err)
	}
	if _, err := s.TakeChallenge(ctx, id, "login", now); !errors.Is(err, passkey.ErrNotFound) {
		t.Fatalf("wrong kind: %v, want ErrNotFound", err)
	}
}

// Writing a challenge clears the ones that expired over an hour ago.
func TestPutChallengePurgesOldChallenges(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	db, _ := testdb.NewDB(t).DB()
	now := time.Now()
	put := func(exp time.Time) string {
		id, err := s.PutChallenge(ctx, passkey.Challenge{Kind: "login", Origin: "https://x", SessionData: []byte(`{}`), ExpiresAt: exp})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	old := put(now.Add(-2 * time.Hour))
	recent := put(now.Add(-time.Minute)) // expired, but within the hour
	put(now.Add(5 * time.Minute))
	count := func(id string) int {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM passkey_challenges WHERE id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(old) != 0 {
		t.Error("challenge expired two hours ago survived a write")
	}
	if count(recent) != 1 {
		t.Error("recently expired challenge was purged")
	}
}

func TestUserIDForEmailIsCaseInsensitive(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	gdb := testdb.NewDB(t)
	db, _ := gdb.DB()
	if _, err := db.ExecContext(ctx, `INSERT INTO auth_identities (cognito_sub, pool, user_id, email) VALUES ('sub-1','sellers','u-9','Seller@Example.com')`); err != nil {
		t.Fatal(err)
	}
	got, err := s.UserIDForEmail(ctx, "SELLER@example.COM")
	if err != nil || got != "u-9" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := s.UserIDForEmail(ctx, "nobody@example.com"); !errors.Is(err, passkey.ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestUserIDForEmailInPoolIgnoresOtherPools(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	gdb := testdb.NewDB(t)
	db, _ := gdb.DB()
	if _, err := db.ExecContext(ctx, `INSERT INTO auth_identities (cognito_sub, pool, user_id, email) VALUES ('sub-s','sellers','u-seller','x@example.com'), ('sub-c','shoppers','u-shopper','x@example.com')`); err != nil {
		t.Fatal(err)
	}
	if got, err := s.UserIDForEmailInPool(ctx, "sellers", "X@example.com"); err != nil || got != "u-seller" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := s.UserIDForEmailInPool(ctx, "other", "x@example.com"); !errors.Is(err, passkey.ErrNotFound) {
		t.Fatalf("other pool: %v", err)
	}
}

func TestEmailForUser(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	gdb := testdb.NewDB(t)
	db, _ := gdb.DB()
	if _, err := db.ExecContext(ctx, `INSERT INTO auth_identities (cognito_sub, pool, user_id, email) VALUES ('sub-2','sellers','u-8','seller@example.com')`); err != nil {
		t.Fatal(err)
	}
	if got, err := s.EmailForUser(ctx, "u-8"); err != nil || got != "seller@example.com" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := s.EmailForUser(ctx, "u-none"); !errors.Is(err, passkey.ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}
