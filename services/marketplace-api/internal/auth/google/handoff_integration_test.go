//go:build integration

package google_test

import (
	"context"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/auth/google"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// A jti claims once; rows an hour past expiry are swept by the next claim.
func TestPostgresReplayAgainstGoogleHandoffCodes(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "public.google_handoff_codes")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	r := google.NewPostgresReplay(db)
	exp := time.Now().Add(30 * time.Second)

	if first, err := r.Claim(ctx, "jti-1", exp); err != nil || !first {
		t.Fatalf("first claim: %v %v", first, err)
	}
	if first, err := r.Claim(ctx, "jti-1", exp); err != nil || first {
		t.Fatalf("replay: %v %v", first, err)
	}

	if _, err := r.Claim(ctx, "old", time.Now().Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Claim(ctx, "jti-2", exp); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM google_handoff_codes WHERE jti = 'old'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("expired row not swept: %d %v", n, err)
	}
}
