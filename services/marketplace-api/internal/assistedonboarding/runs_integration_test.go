//go:build integration

package assistedonboarding_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// One open request per store, a new run once the last one closed, and asking a person only once.
func TestOneOpenRequestPerStore(t *testing.T) {
	db := testdb.NewTx(t)
	tenantID, storeID := uuid.NewString(), uuid.NewString()
	testdb.SeedStore(t, db, uuid.MustParse(tenantID), uuid.MustParse(storeID))
	repo := assistedonboarding.NewRepository(db)
	ctx := context.Background()
	now := time.Now().UTC()

	first, err := repo.GetOrCreateDraft(ctx, tenantID, storeID, "u")
	require.NoError(t, err)
	require.Equal(t, assistedonboarding.KindAI, first.Kind, "a new draft is an AI run until the seller asks a person")
	ok, err := repo.StartAI(ctx, *first, "u", now, assistedonboarding.AIState{About: assistedonboarding.About{Note: "hi"}})
	require.NoError(t, err)
	require.True(t, ok)
	again, err := repo.GetOrCreateDraft(ctx, tenantID, storeID, "u")
	require.NoError(t, err)
	require.Equal(t, first.ID, again.ID, "an open run blocks a second one")
	require.Equal(t, assistedonboarding.StatusReading, again.Status)
	require.Equal(t, "hi", again.AI.About.Note)

	n, err := repo.CountAIRuns(ctx, storeID, now.Add(-time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 1, n)

	ok, err = repo.UpdateAI(ctx, first.ID, []string{assistedonboarding.StatusReading}, assistedonboarding.StatusCompleted, again.AI)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.UpdateAI(ctx, first.ID, []string{assistedonboarding.StatusReading}, assistedonboarding.StatusCompleted, again.AI)
	require.NoError(t, err)
	require.False(t, ok, "a stale transition must not apply")

	second, err := repo.GetOrCreateDraft(ctx, tenantID, storeID, "u")
	require.NoError(t, err)
	require.NotEqual(t, first.ID, second.ID, "after a run closes the next one is a new row")
	ok, err = repo.Submit(ctx, *second, "please help", "v", "u", now)
	require.NoError(t, err)
	require.True(t, ok)
	got, err := repo.GetByID(ctx, second.ID)
	require.NoError(t, err)
	require.Equal(t, assistedonboarding.KindStaff, got.Kind)

	// Even after the staff request completes, a store asks a person only once.
	require.NoError(t, db.Exec(`UPDATE assisted_onboarding_requests SET status = 'completed' WHERE id = ?`, second.ID).Error)
	third, err := repo.GetOrCreateDraft(ctx, tenantID, storeID, "u")
	require.NoError(t, err)
	_, err = repo.Submit(ctx, *third, "again", "v", "u", now)
	require.ErrorIs(t, err, assistedonboarding.ErrAlreadyAsked)
}

// Totals add up the usage saved on runs (other runs in the shared test database are taken as a baseline).
func TestAIUsageTotals(t *testing.T) {
	db := testdb.NewTx(t)
	repo := assistedonboarding.NewRepository(db)
	ctx := context.Background()
	since := time.Now().UTC().Add(-time.Hour)
	before, err := repo.AIUsageTotals(ctx, since)
	require.NoError(t, err)

	for i, usd := range []float64{0.02, 0.5} {
		tenantID, storeID := uuid.NewString(), uuid.NewString()
		testdb.SeedStore(t, db, uuid.MustParse(tenantID), uuid.MustParse(storeID))
		req, err := repo.GetOrCreateDraft(ctx, tenantID, storeID, "u")
		require.NoError(t, err)
		st := assistedonboarding.AIState{Usage: &assistedonboarding.AIUsage{Calls: 3 + i, InputTokens: 1000, OutputTokens: 2000, USD: usd}}
		ok, err := repo.StartAI(ctx, *req, "u", time.Now().UTC(), st)
		require.NoError(t, err)
		require.True(t, ok)
	}

	after, err := repo.AIUsageTotals(ctx, since)
	require.NoError(t, err)
	require.Equal(t, 2, after.Runs-before.Runs)
	require.Equal(t, 2, after.Stores-before.Stores)
	require.Equal(t, 7, after.Calls-before.Calls)
	require.Equal(t, 2000, after.InputTokens-before.InputTokens)
	require.Equal(t, 4000, after.OutputTokens-before.OutputTokens)
	require.InDelta(t, 0.52, after.USD-before.USD, 1e-9)
}
