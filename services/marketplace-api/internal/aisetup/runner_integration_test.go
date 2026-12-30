//go:build integration

package aisetup_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/aigateway"
	"github.com/mark8ly/marketplace-api/internal/aisetup"
	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/mark8ly/onboard"
)

// store is a fake shop: products it has are listed back, so a second Create only adds what is missing.
type store struct {
	mu        sync.Mutex
	products  map[string]bool
	posts     map[string]int
	failFirst string   // handle whose first create fails
	branding  []string // bodies of PUT branding
}

func (s *store) Call(_ context.Context, method, rel string, payload any) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	body, _ := json.Marshal(payload)
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	key := method + " " + strings.SplitN(rel, "?", 2)[0]
	switch key {
	case "GET products":
		rows := []string{}
		for h := range s.products {
			rows = append(rows, `{"id":"p-`+h+`","handle":"`+h+`"}`)
		}
		return json.RawMessage(`{"data":[` + strings.Join(rows, ",") + `]}`), nil
	case "POST products":
		h, _ := m["handle"].(string)
		s.posts[h]++
		if h == s.failFirst && s.posts[h] == 1 {
			return nil, errors.New("temporarily unavailable")
		}
		s.products[h] = true
		return json.RawMessage(`{"id":"p-` + h + `","variants":[]}`), nil
	case "PUT branding":
		s.branding = append(s.branding, string(body))
		return json.RawMessage(`{"data":{}}`), nil
	case "POST warehouses", "POST categories", "POST coupons":
		return json.RawMessage(`{"data":{"id":"x"}}`), nil
	}
	return json.RawMessage(`{"data":[]}`), nil
}
func (s *store) UploadProductImage(context.Context, string, string, []byte, string, int) error {
	return nil
}
func (s *store) UploadBrandingAsset(context.Context, string, string, []byte, string) (string, error) {
	return "", nil
}

type noAI struct{}

func (noAI) JSON(context.Context, string, string, string, map[string]any, any) (aigateway.Usage, error) {
	return aigateway.Usage{}, nil
}

type queue struct {
	mu     sync.Mutex
	staged []string
}

func (q *queue) Enqueue(_ context.Context, stage, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.staged = append(q.staged, stage)
	return nil
}

func setup(t *testing.T) (context.Context, *assistedonboarding.Request, assistedonboarding.Repository, *aisetup.Runner, *store, *queue) {
	// A pooled connection (not one transaction): Create is exercised concurrently.
	db := testdb.NewDB(t)
	tenantID, storeID := uuid.NewString(), uuid.NewString()
	testdb.SeedStore(t, db, uuid.MustParse(tenantID), uuid.MustParse(storeID))
	t.Cleanup(func() { db.Exec(`DELETE FROM assisted_onboarding_requests WHERE store_id = ?`, storeID) })
	repo := assistedonboarding.NewRepository(db)
	ctx := context.Background()
	req, err := repo.GetOrCreateDraft(ctx, tenantID, storeID, "u")
	require.NoError(t, err)
	s := &store{products: map[string]bool{}, posts: map[string]int{}}
	q := &queue{}
	blobs := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(blobs.Close)
	r := aisetup.NewRunner(repo, nil, noAI{}, func(assistedonboarding.Request) onboard.Caller { return s }, slog.Default()).WithJobs(q)
	return ctx, req, repo, r, s, q
}

func readyToCheck(t *testing.T, ctx context.Context, repo assistedonboarding.Repository, req *assistedonboarding.Request) {
	ok, err := repo.StartAI(ctx, *req, "u", time.Now(), assistedonboarding.AIState{})
	require.NoError(t, err)
	require.True(t, ok)
	plan := onboard.Validate(onboard.Plan{
		Categories: []onboard.Category{{Code: "shirts", Name: "Shirts"}},
		Products: []onboard.Product{
			{Code: "blue", Title: "Blue", Category: "shirts", Status: "active", Variants: []onboard.Variant{{SKU: "B-1", Price: "10"}}},
			{Code: "red", Title: "Red", Category: "shirts", Status: "active", Variants: []onboard.Variant{{SKU: "R-1", Price: "10"}}},
		},
	})
	require.Empty(t, plan.Issues)
	ok, err = repo.UpdateAI(ctx, req.ID, []string{assistedonboarding.StatusReading}, assistedonboarding.StatusReadyToCheck, assistedonboarding.AIState{Plan: &plan})
	require.NoError(t, err)
	require.True(t, ok)
}

func TestCreateTwiceIsIdempotent(t *testing.T) {
	ctx, req, repo, r, s, q := setup(t)
	readyToCheck(t, ctx, repo, req)
	s.failFirst = "red"

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() { defer wg.Done(); _, errs[i] = r.Create(ctx, req.TenantID, req.StoreID) }()
	}
	wg.Wait()
	require.True(t, (errs[0] == nil) != (errs[1] == nil), "exactly one of two concurrent Creates starts: %v", errs)
	require.Equal(t, []string{aisetup.StageCreate}, q.staged)

	require.NoError(t, r.Run(ctx, aisetup.StageCreate, req.ID))
	got, err := repo.GetByID(ctx, req.ID)
	require.NoError(t, err)
	require.Equal(t, assistedonboarding.StatusReadyToCheck, got.Status, "a partial failure goes back to the check step")
	require.Contains(t, got.AI.Error, "could not be created")

	_, err = r.Create(ctx, req.TenantID, req.StoreID)
	require.NoError(t, err)
	require.NoError(t, r.Run(ctx, aisetup.StageCreate, req.ID))
	require.NoError(t, r.Run(ctx, aisetup.StageCreate, req.ID), "a redelivered message is a no-op")
	got, err = repo.GetByID(ctx, req.ID)
	require.NoError(t, err)
	require.Equal(t, assistedonboarding.StatusCompleted, got.Status)
	require.Equal(t, map[string]int{"blue": 1, "red": 2}, s.posts, "the retry creates only what is missing")
}

func TestAIRunScopedToStore(t *testing.T) {
	ctx, req, repo, r, _, _ := setup(t)
	readyToCheck(t, ctx, repo, req)
	other := uuid.NewString()
	_, err := r.Create(ctx, other, req.StoreID)
	require.True(t, errors.Is(err, &apperrors.Error{Code: apperrors.CodeNotFound}), "another tenant: %v", err)
	_, err = r.SavePlan(ctx, other, req.StoreID, onboard.Plan{})
	require.True(t, errors.Is(err, &apperrors.Error{Code: apperrors.CodeNotFound}), "another tenant: %v", err)
	_, err = r.Create(ctx, req.TenantID, uuid.NewString())
	require.Error(t, err, "another store")
}

func TestStartRateLimited(t *testing.T) {
	ctx, req, repo, r, _, _ := setup(t)
	require.NoError(t, repo.UpsertFile(ctx, &assistedonboarding.File{RequestID: req.ID, RelativePath: "data/p.csv", ContentType: "text/csv", StorageKey: "k"}))
	files, _ := repo.ListFiles(ctx, req.ID)
	_, err := repo.MarkUploaded(ctx, req.ID, files[0].ID, 10, assistedonboarding.MaxTotalBytes)
	require.NoError(t, err)
	for range assistedonboarding.MaxAIAttemptsPerDay {
		_, err := r.Start(ctx, req.TenantID, req.StoreID, "u", true, assistedonboarding.About{})
		require.NoError(t, err)
		cur, _ := repo.GetByID(ctx, req.ID)
		_, err = repo.UpdateAI(ctx, cur.ID, []string{assistedonboarding.StatusReading}, assistedonboarding.StatusFailed, cur.AI)
		require.NoError(t, err)
		// a new draft is not needed: a failed run is retried in place, and still counts
	}
	_, err = r.Start(ctx, req.TenantID, req.StoreID, "u", true, assistedonboarding.About{})
	require.True(t, errors.Is(err, &apperrors.Error{Code: apperrors.CodeRateLimited}), "one attempt over the daily limit: %v", err)
}

// Archiving a store and opening another must not reset the AI budget: runs are capped per tenant too.
func TestStartRateLimitedPerTenant(t *testing.T) {
	ctx, req, repo, r, _, _ := setup(t)
	db := testdb.NewDB(t)
	now := time.Now().UTC()
	stores := []string{}
	for range (assistedonboarding.MaxTenantAIRunsPerDay + assistedonboarding.MaxAIAttemptsPerDay - 1) / assistedonboarding.MaxAIAttemptsPerDay {
		storeID := uuid.NewString()
		testdb.SeedStore(t, db, uuid.MustParse(req.TenantID), uuid.MustParse(storeID))
		t.Cleanup(func() { db.Exec(`DELETE FROM assisted_onboarding_requests WHERE store_id = ?`, storeID) })
		stores = append(stores, storeID)
	}
	for i := range assistedonboarding.MaxTenantAIRunsPerDay {
		d, err := repo.GetOrCreateDraft(ctx, req.TenantID, stores[i/assistedonboarding.MaxAIAttemptsPerDay], "u")
		require.NoError(t, err)
		ok, err := repo.StartAI(ctx, *d, "u", now, assistedonboarding.AIState{})
		require.NoError(t, err)
		require.True(t, ok)
		ok, err = repo.UpdateAI(ctx, d.ID, []string{assistedonboarding.StatusReading}, assistedonboarding.StatusCompleted, d.AI)
		require.NoError(t, err)
		require.True(t, ok)
	}
	require.NoError(t, repo.UpsertFile(ctx, &assistedonboarding.File{RequestID: req.ID, RelativePath: "data/p.csv", ContentType: "text/csv", StorageKey: "k"}))
	files, _ := repo.ListFiles(ctx, req.ID)
	_, err := repo.MarkUploaded(ctx, req.ID, files[0].ID, 10, assistedonboarding.MaxTotalBytes)
	require.NoError(t, err)
	_, err = r.Start(ctx, req.TenantID, req.StoreID, "u", true, assistedonboarding.About{})
	require.True(t, errors.Is(err, &apperrors.Error{Code: apperrors.CodeRateLimited}), "a fresh store of a tenant over its daily runs: %v", err)
}

// countedRun runs the store's open draft to Check and then closes it, as a finished AI run.
func countedRun(t *testing.T, ctx context.Context, repo assistedonboarding.Repository, tenantID, storeID string) {
	t.Helper()
	d, err := repo.GetOrCreateDraft(ctx, tenantID, storeID, "u")
	require.NoError(t, err)
	ok, err := repo.StartAI(ctx, *d, "u", time.Now().UTC(), assistedonboarding.AIState{})
	require.NoError(t, err)
	require.True(t, ok)
	for _, step := range [][2]string{{assistedonboarding.StatusReading, assistedonboarding.StatusReadyToCheck}, {assistedonboarding.StatusReadyToCheck, assistedonboarding.StatusCompleted}} {
		ok, err = repo.UpdateAI(ctx, d.ID, []string{step[0]}, step[1], d.AI)
		require.NoError(t, err)
		require.True(t, ok)
	}
}

func withDataFile(t *testing.T, ctx context.Context, repo assistedonboarding.Repository, id string) {
	t.Helper()
	require.NoError(t, repo.UpsertFile(ctx, &assistedonboarding.File{RequestID: id, RelativePath: "data/p.csv", ContentType: "text/csv", StorageKey: "k"}))
	files, _ := repo.ListFiles(ctx, id)
	_, err := repo.MarkUploaded(ctx, id, files[0].ID, 10, assistedonboarding.MaxTotalBytes)
	require.NoError(t, err)
}

// A store gets 3 AI runs for life. A run counts once it reaches Check; staff can grant more.
func TestStoreLifetimeRunsAndGrants(t *testing.T) {
	ctx, req, repo, r, _, _ := setup(t)
	require.NoError(t, repo.DeleteDraft(ctx, req.ID))
	left, err := r.RunsLeft(ctx, req.StoreID)
	require.NoError(t, err)
	require.Equal(t, assistedonboarding.MaxAIRunsPerStore, left)

	for range assistedonboarding.MaxAIRunsPerStore {
		countedRun(t, ctx, repo, req.TenantID, req.StoreID)
	}
	left, err = r.RunsLeft(ctx, req.StoreID)
	require.NoError(t, err)
	require.Zero(t, left)

	d, err := repo.GetOrCreateDraft(ctx, req.TenantID, req.StoreID, "u")
	require.NoError(t, err)
	withDataFile(t, ctx, repo, d.ID)
	_, err = r.Start(ctx, req.TenantID, req.StoreID, "u", true, assistedonboarding.About{})
	require.True(t, errors.Is(err, &apperrors.Error{Code: apperrors.CodeRateLimited}), "a store past its runs: %v", err)
	require.Contains(t, err.Error(), "used its 3 AI setups")

	require.NoError(t, repo.GrantAIRuns(ctx, req.TenantID, req.StoreID, 3, "staff@example.com", "new season"))
	left, err = r.RunsLeft(ctx, req.StoreID)
	require.NoError(t, err)
	require.Equal(t, 3, left)
	_, err = r.Start(ctx, req.TenantID, req.StoreID, "u", true, assistedonboarding.About{})
	require.NoError(t, err, "a granted run starts")
}

// A run that fails before Check (unreadable file, gateway down) does not use up the store's runs.
func TestFailedRunDoesNotCount(t *testing.T) {
	ctx, req, repo, r, _, _ := setup(t)
	withDataFile(t, ctx, repo, req.ID)
	_, err := r.Start(ctx, req.TenantID, req.StoreID, "u", true, assistedonboarding.About{})
	require.NoError(t, err)
	cur, _ := repo.GetByID(ctx, req.ID)
	ok, err := repo.UpdateAI(ctx, cur.ID, []string{assistedonboarding.StatusReading}, assistedonboarding.StatusFailed, cur.AI)
	require.NoError(t, err)
	require.True(t, ok)
	left, err := r.RunsLeft(ctx, req.StoreID)
	require.NoError(t, err)
	require.Equal(t, assistedonboarding.MaxAIRunsPerStore, left)
}

func TestCreateLeavesReturnPolicyToPagesStep(t *testing.T) {
	ctx, req, repo, r, s, _ := setup(t)
	readyToCheck(t, ctx, repo, req)
	cur, err := repo.GetByID(ctx, req.ID)
	require.NoError(t, err)
	st := cur.AI
	st.Plan.Policy = "Returns from the product file"
	ok, err := repo.UpdateAI(ctx, req.ID, []string{assistedonboarding.StatusReadyToCheck}, assistedonboarding.StatusReadyToCheck, st)
	require.NoError(t, err)
	require.True(t, ok)

	_, err = r.Create(ctx, req.TenantID, req.StoreID)
	require.NoError(t, err)
	require.NoError(t, r.Run(ctx, aisetup.StageCreate, req.ID))
	for _, b := range s.branding {
		require.NotContains(t, b, "return_policy", "the catalogue step must not write the return policy; only an approved Returns page may")
	}
}

// A later run reuses the consent the seller gave on a finished run, so the add-more screen need not ask again.
func TestLaterRunReusesConsent(t *testing.T) {
	ctx, req, repo, r, _, _ := setup(t)
	withDataFile(t, ctx, repo, req.ID)
	_, err := r.Start(ctx, req.TenantID, req.StoreID, "u", false, assistedonboarding.About{})
	require.True(t, errors.Is(err, &apperrors.Error{Code: apperrors.CodeValidationFailed}), "a first run needs consent: %v", err)
	at, err := r.ConsentedAt(ctx, req.StoreID)
	require.NoError(t, err)
	require.Nil(t, at)

	require.NoError(t, repo.DeleteDraft(ctx, req.ID))
	countedRun(t, ctx, repo, req.TenantID, req.StoreID)
	at, err = r.ConsentedAt(ctx, req.StoreID)
	require.NoError(t, err)
	require.NotNil(t, at, "a finished run's consent is on record")

	d, err := repo.GetOrCreateDraft(ctx, req.TenantID, req.StoreID, "u")
	require.NoError(t, err)
	withDataFile(t, ctx, repo, d.ID)
	_, err = r.Start(ctx, req.TenantID, req.StoreID, "u", false, assistedonboarding.About{})
	require.NoError(t, err, "a later run starts without the box ticked again")
}

// A ticked page with blanks left goes in as an unpublished draft, so it must not block Create.
func TestCreateAcceptsDraftPages(t *testing.T) {
	ctx, req, repo, r, _, _ := setup(t)
	readyToCheck(t, ctx, repo, req)
	cur, err := repo.GetByID(ctx, req.ID)
	require.NoError(t, err)
	st := cur.AI
	st.Pages = &assistedonboarding.PagesState{Pages: []assistedonboarding.PageDraftItem{
		{Slug: "faq", Title: "FAQ", Body: "Ask us.", Status: assistedonboarding.PageApproved},
		{Slug: "privacy", Title: "Privacy", Body: "We keep [details of what customer data is collected].", Status: assistedonboarding.PageDraft},
	}}
	ok, err := repo.UpdateAI(ctx, req.ID, []string{assistedonboarding.StatusReadyToCheck}, assistedonboarding.StatusReadyToCheck, st)
	require.NoError(t, err)
	require.True(t, ok)

	got, err := r.Create(ctx, req.TenantID, req.StoreID)
	require.NoError(t, err)
	require.Equal(t, assistedonboarding.StatusCreating, got.Status)
}
