//go:build integration

package maintenance

import (
	"context"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// The real table: upsert, read back, and fail open on a stale row.
func TestDBStoreRoundTrip(t *testing.T) {
	db := testdb.NewTx(t)
	ctx := context.Background()
	s := dbStore{db}

	if _, found, err := s.load(ctx); err != nil || found {
		// The migration creates no row; a fresh database reads as open.
		if err != nil {
			t.Fatal(err)
		}
		db.Exec(`DELETE FROM platform_maintenance`)
	}

	msg := "Back at two."
	ends := time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC)
	now := time.Now().UTC().Truncate(time.Microsecond)
	on := row{State: State{Active: true, Surfaces: []string{Storefront, Admin}, Message: &msg, EndsAt: &ends}, CheckedAt: now}
	if err := s.save(ctx, on); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.load(ctx)
	if err != nil || !found || !got.Active || len(got.Surfaces) != 2 || *got.Message != msg || !got.EndsAt.Equal(ends) || !got.CheckedAt.Equal(now) {
		t.Fatalf("load = %+v %v %v", got, found, err)
	}
	if err := s.save(ctx, row{State: State{}, CheckedAt: now}); err != nil {
		t.Fatal(err)
	}
	got, _, _ = s.load(ctx)
	if got.Active || got.Message != nil || len(got.Surfaces) != 0 {
		t.Fatalf("upsert did not replace the row: %+v", got)
	}

	if err := s.save(ctx, row{State: on.State, CheckedAt: time.Now().Add(-2 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if NewReader(db, nil).Blocks(ctx, Admin) {
		t.Fatal("a stale row must read as open")
	}
	if err := s.save(ctx, on); err != nil {
		t.Fatal(err)
	}
	if !NewReader(db, nil).Blocks(ctx, Admin) {
		t.Fatal("a fresh row must block")
	}
	var n int64
	db.Raw(`SELECT count(*) FROM platform_maintenance`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d rows; the table holds one", n)
	}
}
