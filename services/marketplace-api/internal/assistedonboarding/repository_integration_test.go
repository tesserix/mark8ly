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

func TestRepository_DraftUploadSubmitAndQueue(t *testing.T) {
	db := testdb.NewTx(t)
	tenantID, storeID := uuid.NewString(), uuid.NewString()
	testdb.SeedStore(t, db, uuid.MustParse(tenantID), uuid.MustParse(storeID))
	repo := assistedonboarding.NewRepository(db)
	ctx := context.Background()

	req, err := repo.GetOrCreateDraft(ctx, tenantID, storeID, "user-1")
	require.NoError(t, err)
	again, err := repo.GetOrCreateDraft(ctx, tenantID, storeID, "user-2")
	require.NoError(t, err)
	require.Equal(t, req.ID, again.ID, "one request per store")

	f := assistedonboarding.File{RequestID: req.ID, RelativePath: "data/products.csv", ContentType: "text/csv",
		StorageKey: assistedonboarding.StorageKey(tenantID, req.ID, "data/products.csv")}
	require.NoError(t, repo.UpsertFile(ctx, &f))
	require.NotEmpty(t, f.ID)
	ok, err := repo.MarkUploaded(ctx, req.ID, f.ID, 42, assistedonboarding.MaxTotalBytes)
	require.NoError(t, err)
	require.True(t, ok)

	// Re-uploading the same path reopens the same row rather than duplicating it.
	re := assistedonboarding.File{RequestID: req.ID, RelativePath: "data/products.csv", ContentType: "text/csv", StorageKey: f.StorageKey}
	require.NoError(t, repo.UpsertFile(ctx, &re))
	require.Equal(t, f.ID, re.ID)
	files, err := repo.ListFiles(ctx, req.ID)
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Nil(t, files[0].UploadedAt, "a replaced object is not uploaded until completed again")
	ok, err = repo.MarkUploaded(ctx, req.ID, f.ID, 42, assistedonboarding.MaxTotalBytes)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.MarkUploaded(ctx, req.ID, f.ID, 42, 41)
	require.NoError(t, err)
	require.False(t, ok, "a write that would exceed the request total must not apply")
	ok, err = repo.MarkUploaded(ctx, req.ID, f.ID, 42, assistedonboarding.MaxTotalBytes)
	require.NoError(t, err)
	require.True(t, ok)

	n, bytes, err := repo.FileTotals(ctx, req.ID)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.EqualValues(t, 42, bytes)

	queued, _, err := repo.List(ctx, "", 25, 0)
	require.NoError(t, err)
	for _, r := range queued {
		require.NotEqual(t, req.ID, r.ID, "drafts are private to the merchant")
	}

	ok, err = repo.Submit(ctx, *req, "help please", assistedonboarding.TemplateVersion, "user-1", time.Now())
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.Submit(ctx, *req, "twice", assistedonboarding.TemplateVersion, "user-1", time.Now())
	require.NoError(t, err)
	require.False(t, ok, "the second submit must not win")

	rows, total, err := repo.List(ctx, assistedonboarding.StatusRequested, 25, 0)
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(1))
	var found *assistedonboarding.Summary
	for i := range rows {
		if rows[i].ID == req.ID {
			found = &rows[i]
		}
	}
	require.NotNil(t, found)
	require.Equal(t, 1, found.UploadedFiles)
	require.NotEmpty(t, found.StoreSlug)

	moved, err := repo.UpdateStaff(ctx, req.ID, assistedonboarding.StatusRequested, assistedonboarding.StatusInProgress, "started", "sam")
	require.NoError(t, err)
	require.True(t, moved)
	stale, err := repo.UpdateStaff(ctx, req.ID, assistedonboarding.StatusRequested, assistedonboarding.StatusCompleted, "", "")
	require.NoError(t, err)
	require.False(t, stale, "a transition from a stale status must not apply")
}

func TestSubmitRecordsOneScopedEventAndAudit(t *testing.T) {
	db := testdb.NewTx(t)
	tenant, store, user := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testdb.SeedStore(t, db, uuid.MustParse(tenant), uuid.MustParse(store))
	repo := assistedonboarding.NewRepository(db)
	ctx := context.Background()
	req, err := repo.GetOrCreateDraft(ctx, tenant, store, user)
	require.NoError(t, err)
	wrong := *req
	wrong.TenantID = uuid.NewString()
	won, err := repo.Submit(ctx, wrong, "private note", assistedonboarding.TemplateVersion, user, time.Now())
	require.NoError(t, err)
	require.False(t, won)
	for _, win := range []bool{true, false} {
		ok, err := repo.Submit(ctx, *req, "private note", assistedonboarding.TemplateVersion, user, time.Now())
		require.NoError(t, err)
		require.Equal(t, win, ok)
	}
	var count int64
	require.NoError(t, db.Table("assisted_onboarding_events").Where("tenant_id=? AND store_id=? AND request_id=?", tenant, store, req.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Table("audit_logs").Where("tenant_id=? AND store_id=? AND resource_id=? AND actor_user_id=? AND action=? AND metadata->>'consent_version'=? AND metadata::text NOT LIKE '%private note%'", tenant, store, req.ID, user, "assisted_onboarding.requested", assistedonboarding.ConsentVersion).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestNoticeLeaseRetryAndAcknowledgement(t *testing.T) {
	db := testdb.NewTx(t)
	tenant, store := uuid.NewString(), uuid.NewString()
	testdb.SeedStore(t, db, uuid.MustParse(tenant), uuid.MustParse(store))
	repo := assistedonboarding.NewRepository(db)
	ctx := context.Background()
	req, err := repo.GetOrCreateDraft(ctx, tenant, store, "owner")
	require.NoError(t, err)
	ok, err := repo.Submit(ctx, *req, "help", assistedonboarding.TemplateVersion, "owner", time.Now())
	require.NoError(t, err)
	require.True(t, ok)
	claim := func() *assistedonboarding.Notice {
		n, err := repo.ClaimNotice(ctx, req.ID)
		require.NoError(t, err)
		return n
	}
	first := claim()
	require.NotNil(t, first)
	require.Equal(t, tenant, first.TenantID)
	require.Equal(t, store, first.StoreID)
	require.Nil(t, claim())
	require.NoError(t, repo.FinishNotice(ctx, *first, false))
	require.Nil(t, claim())
	require.NoError(t, db.Exec("UPDATE assisted_onboarding_events SET available_at=now() WHERE request_id=?", req.ID).Error)
	second := claim()
	require.NotNil(t, second)
	require.Equal(t, 2, second.Attempt)
	require.NoError(t, repo.FinishNotice(ctx, *first, true))
	before, err := repo.GetByID(ctx, req.ID)
	require.NoError(t, err)
	require.Nil(t, before.SlackNotifiedAt)
	require.NoError(t, repo.FinishNotice(ctx, *second, true))
	after, err := repo.GetByID(ctx, req.ID)
	require.NoError(t, err)
	require.NotNil(t, after.SlackNotifiedAt)
	require.Nil(t, claim())
}

func TestFailedDeliveryStopsAfterEightAttempts(t *testing.T) {
	db := testdb.NewTx(t)
	tenant, store := uuid.NewString(), uuid.NewString()
	testdb.SeedStore(t, db, uuid.MustParse(tenant), uuid.MustParse(store))
	repo := assistedonboarding.NewRepository(db)
	ctx := context.Background()
	req, err := repo.GetOrCreateDraft(ctx, tenant, store, "owner")
	require.NoError(t, err)
	ok, err := repo.Submit(ctx, *req, "help", assistedonboarding.TemplateVersion, "owner", time.Now())
	require.NoError(t, err)
	require.True(t, ok)
	for attempt := 1; attempt <= 8; attempt++ {
		require.NoError(t, db.Exec("UPDATE assisted_onboarding_events SET available_at=now() WHERE request_id=? AND available_at IS NOT NULL", req.ID).Error)
		n, err := repo.ClaimNotice(ctx, req.ID)
		require.NoError(t, err)
		require.NotNil(t, n)
		require.Equal(t, attempt, n.Attempt)
		require.NoError(t, repo.FinishNotice(ctx, *n, false))
	}
	var dead int64
	require.NoError(t, db.Table("assisted_onboarding_events").Where("request_id=? AND dead_lettered_at IS NOT NULL AND available_at IS NULL AND delivered_at IS NULL", req.ID).Count(&dead).Error)
	require.EqualValues(t, 1, dead)
}

func reviewReady(t *testing.T) (assistedonboarding.Repository, *assistedonboarding.Request, func(where string, args ...any) int64) {
	t.Helper()
	db := testdb.NewTx(t)
	tenant, store := uuid.NewString(), uuid.NewString()
	testdb.SeedStore(t, db, uuid.MustParse(tenant), uuid.MustParse(store))
	repo := assistedonboarding.NewRepository(db)
	ctx := context.Background()
	req, err := repo.GetOrCreateDraft(ctx, tenant, store, "owner")
	require.NoError(t, err)
	ok, err := repo.Submit(ctx, *req, "help", assistedonboarding.TemplateVersion, "owner", time.Now())
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.UpdateStaff(ctx, req.ID, assistedonboarding.StatusRequested, assistedonboarding.StatusReadyForReview, "", "sam")
	require.NoError(t, err)
	require.True(t, ok)
	req, err = repo.GetByID(ctx, req.ID)
	require.NoError(t, err)
	require.NotNil(t, req.ReviewRequestedAt)
	require.Empty(t, req.ChangeRequests)
	count := func(where string, args ...any) int64 {
		var n int64
		require.NoError(t, db.Table("audit_logs").Where("tenant_id = ? AND store_id = ? AND resource_id = ?", tenant, store, req.ID).
			Where(where, args...).Count(&n).Error)
		return n
	}
	return repo, req, count
}

func TestReviewChangeRoundsAreCappedAndAudited(t *testing.T) {
	repo, req, audits := reviewReady(t)
	ctx := context.Background()
	owner := uuid.NewString()
	for round := 1; round <= assistedonboarding.MaxChangeRounds+1; round++ {
		ok, err := repo.Review(ctx, *req, assistedonboarding.StatusChangesRequested,
			&assistedonboarding.ChangeRequest{Note: "fix logo", At: time.Now().UTC()}, owner, time.Now())
		require.NoError(t, err)
		require.Equal(t, round <= assistedonboarding.MaxChangeRounds, ok, "round %d", round)
		_, err = repo.UpdateStaff(ctx, req.ID, assistedonboarding.StatusChangesRequested, assistedonboarding.StatusReadyForReview, "", "")
		require.NoError(t, err)
	}
	got, err := repo.GetByID(ctx, req.ID)
	require.NoError(t, err)
	require.Len(t, got.ChangeRequests, assistedonboarding.MaxChangeRounds)
	require.Equal(t, "fix logo", got.ChangeRequests[1].Note)
	require.EqualValues(t, 2, audits("action = ? AND actor_user_id = ? AND metadata::text NOT LIKE '%fix logo%'", "assisted_onboarding.changes_requested", owner))
	require.EqualValues(t, 1, audits("metadata->>'change_round' = '2'"))
}

func TestReviewIsScopedAndApprovalCompletes(t *testing.T) {
	repo, req, audits := reviewReady(t)
	ctx := context.Background()
	other := *req
	other.TenantID = uuid.NewString()
	ok, err := repo.Review(ctx, other, assistedonboarding.StatusCompleted, nil, "owner", time.Now())
	require.NoError(t, err)
	require.False(t, ok, "another tenant cannot approve")

	due, err := repo.DueForAutoApprove(ctx, time.Now().Add(-time.Hour), 100)
	require.NoError(t, err)
	for _, d := range due {
		require.NotEqual(t, req.ID, d.ID, "not yet due")
	}
	due, err = repo.DueForAutoApprove(ctx, time.Now().Add(time.Hour), 100)
	require.NoError(t, err)
	require.Contains(t, ids(due), req.ID)

	ok, err = repo.Review(ctx, *req, assistedonboarding.StatusCompleted, nil, "", time.Now())
	require.NoError(t, err)
	require.True(t, ok)
	got, err := repo.GetByID(ctx, req.ID)
	require.NoError(t, err)
	require.Equal(t, assistedonboarding.StatusCompleted, got.Status)
	require.NotNil(t, got.CompletedAt)
	require.EqualValues(t, 1, audits("action = 'assisted_onboarding.auto_approved' AND actor_type = 'system' AND actor_user_id IS NULL"))
	ok, err = repo.Review(ctx, *req, assistedonboarding.StatusCompleted, nil, "owner", time.Now())
	require.NoError(t, err)
	require.False(t, ok, "a decision applies once")
}

func ids(rs []assistedonboarding.Request) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func TestStoreInfoListsLiveWarehousesDefaultFirst(t *testing.T) {
	db := testdb.NewTx(t)
	tenantID, storeID := uuid.NewString(), uuid.NewString()
	testdb.SeedStore(t, db, uuid.MustParse(tenantID), uuid.MustParse(storeID))
	add := func(name string, isDefault bool, archived bool) {
		q := `INSERT INTO warehouses (id, tenant_id, store_id, name, line1, line2, city, region, postal_code, country_code, phone, contact_person, is_default, priority, archived_at)
		      VALUES (?, ?, ?, ?, 'Veldstraat 1', '', 'Gent', '', '9000', 'BE', '+32 9 000 00 00', NULL, ?, 0, CASE WHEN ? THEN now() END)`
		require.NoError(t, db.Exec(q, uuid.NewString(), tenantID, storeID, name, isDefault, archived).Error)
	}
	add("Back room", false, false)
	add("Gent shop", true, false)
	add("Old depot", false, true)

	info, err := assistedonboarding.NewRepository(db).StoreInfo(context.Background(), storeID)
	require.NoError(t, err)
	require.Len(t, info.Warehouses, 2, "archived warehouses are left out")
	w := info.Warehouses[0]
	require.Equal(t, "Gent shop", w.Name, "default first")
	require.Equal(t, []string{"Veldstraat 1", "Gent", "9000", "BE", "+32 9 000 00 00"}, []string{w.Line1, w.City, w.Postcode, w.Country, w.Phone})
}
