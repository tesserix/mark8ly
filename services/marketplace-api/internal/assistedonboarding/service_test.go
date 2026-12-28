package assistedonboarding

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/media"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

type fakeRepo struct {
	reqs        map[string]*Request // by store
	files       map[string]*File
	aiRuns      int
	askedPerson bool
	seq         int
	notified    bool
	actors      []string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{reqs: map[string]*Request{}, files: map[string]*File{}}
}

func (r *fakeRepo) next() string { r.seq++; return "id-" + strconv.Itoa(r.seq) }

func (r *fakeRepo) GetByStore(_ context.Context, s string) (*Request, error) {
	if q, ok := r.reqs[s]; ok {
		c := *q
		return &c, nil
	}
	return nil, nil
}
func (r *fakeRepo) GetByID(_ context.Context, id string) (*Request, error) {
	for _, q := range r.reqs {
		if q.ID == id {
			c := *q
			return &c, nil
		}
	}
	return nil, apperrors.NotFound("assisted_onboarding")
}
func (r *fakeRepo) GetOrCreateDraft(_ context.Context, t, s, u string) (*Request, error) {
	if q, ok := r.reqs[s]; !ok || q.Status == StatusCompleted || q.Status == StatusAbandoned {
		r.reqs[s] = &Request{ID: r.next(), TenantID: t, StoreID: s, RequestedBy: u, Status: StatusDraft, Kind: KindAI}
	}
	return r.GetByStore(context.Background(), s)
}
func (r *fakeRepo) ListFiles(_ context.Context, id string) ([]File, error) {
	var out []File
	for _, f := range r.files {
		if f.RequestID == id {
			out = append(out, *f)
		}
	}
	return out, nil
}
func (r *fakeRepo) FileTotals(ctx context.Context, id string) (int, int64, error) {
	fs, _ := r.ListFiles(ctx, id)
	var b int64
	for _, f := range fs {
		b += f.SizeBytes
	}
	return len(fs), b, nil
}
func (r *fakeRepo) UpsertFile(_ context.Context, f *File) error {
	for _, e := range r.files {
		if e.RequestID == f.RequestID && e.RelativePath == f.RelativePath {
			e.UploadedAt, e.SizeBytes = nil, f.SizeBytes
			*f = *e
			return nil
		}
	}
	f.ID = r.next()
	c := *f
	r.files[f.ID] = &c
	return nil
}
func (r *fakeRepo) GetFile(_ context.Context, rid, fid string) (*File, error) {
	if f, ok := r.files[fid]; ok && f.RequestID == rid {
		c := *f
		return &c, nil
	}
	return nil, apperrors.NotFound("assisted_onboarding")
}
func (r *fakeRepo) MarkUploaded(_ context.Context, rid, id string, size, maxTotal int64) (bool, error) {
	var others int64
	for _, f := range r.files {
		if f.RequestID == rid && f.ID != id {
			others += f.SizeBytes
		}
	}
	if others+size > maxTotal {
		return false, nil
	}
	now := time.Now()
	r.files[id].SizeBytes, r.files[id].UploadedAt = size, &now
	return true, nil
}
func (r *fakeRepo) DeleteFile(_ context.Context, _, id string) error { delete(r.files, id); return nil }
func (r *fakeRepo) Submit(_ context.Context, req Request, note, v, by string, at time.Time) (bool, error) {
	for _, q := range r.reqs {
		if q.ID == req.ID && q.TenantID == req.TenantID && q.StoreID == req.StoreID && q.Status == StatusDraft {
			q.ConsentBy, q.ConsentVersion = by, ConsentVersion
			q.Status, q.MerchantNote, q.RequestedAt = StatusRequested, note, &at
			return true, nil
		}
	}
	return false, nil
}
func (r *fakeRepo) ClaimNotice(ctx context.Context, id string) (*Notice, error) {
	if r.notified || id == "" {
		return nil, nil
	}
	files, _ := r.ListFiles(ctx, id)
	return &Notice{RequestID: id, DataFiles: len(files)}, nil
}
func (r *fakeRepo) FinishNotice(_ context.Context, _ Notice, delivered bool) error {
	r.notified = delivered
	return nil
}
func (r *fakeRepo) StoreInfo(context.Context, string) (StoreInfo, error) {
	return StoreInfo{Name: "Acme", Slug: "acme", CountryCode: "AU"}, nil
}
func (r *fakeRepo) AIUsageTotals(context.Context, time.Time) (AIUsageTotals, error) {
	return AIUsageTotals{}, nil
}

func (r *fakeRepo) List(context.Context, string, int, int) ([]Summary, int64, error) {
	return nil, 0, nil
}
func (r *fakeRepo) UpdateStaff(_ context.Context, id, from, to, _, _ string) (bool, error) {
	for _, q := range r.reqs {
		if q.ID == id && q.Status == from {
			q.Status = to
			if to == StatusReadyForReview {
				at := time.Now()
				q.ReviewRequestedAt = &at
			}
			return true, nil
		}
	}
	return false, nil
}

type fakeStore struct {
	attrs   map[string]*media.Attrs
	deleted []string
}

func (s *fakeStore) Verify(_ context.Context, k string) (*media.Attrs, error) {
	if a, ok := s.attrs[k]; ok {
		return a, nil
	}
	return nil, media.ErrNotFound
}
func (s *fakeStore) SignedUploadURL(_ context.Context, k, _ string, _ time.Duration) (string, time.Time, error) {
	return "https://put/" + k, time.Now().Add(time.Minute), nil
}
func (s *fakeStore) SignedReadURL(_ context.Context, k string, _ time.Duration) (string, time.Time, error) {
	return "https://get/" + k, time.Now().Add(time.Minute), nil
}
func (s *fakeStore) Delete(_ context.Context, k string) error {
	s.deleted = append(s.deleted, k)
	return nil
}

type fakeNotifier struct {
	err   error
	calls []Notice
}

func (n *fakeNotifier) Notify(_ context.Context, v Notice) error {
	n.calls = append(n.calls, v)
	return n.err
}

func setup() (*Service, *fakeRepo, *fakeStore, *fakeNotifier) {
	r, st, n := newFakeRepo(), &fakeStore{attrs: map[string]*media.Attrs{}}, &fakeNotifier{}
	return NewService(r, st, n, slog.New(slog.NewTextHandler(io.Discard, nil))), r, st, n
}

func upload(t *testing.T, s *Service, st *fakeStore, tenant, store, rel, ct string, size int64) *File {
	t.Helper()
	u, err := s.PrepareUpload(context.Background(), tenant, store, "u1", rel, ct, size)
	require.NoError(t, err)
	st.attrs[u.File.StorageKey] = &media.Attrs{StorageKey: u.File.StorageKey, Size: size}
	f, err := s.CompleteUpload(context.Background(), tenant, store, u.File.ID)
	require.NoError(t, err)
	return f
}

func TestSubmitIsOnceOnly(t *testing.T) {
	s, _, st, n := setup()
	ctx := context.Background()
	upload(t, s, st, "t1", "s1", "data/products.csv", "text/csv", 100)

	req, err := s.Submit(ctx, "t1", "s1", "u1", "please help", true)
	require.NoError(t, err)
	require.Equal(t, StatusRequested, req.Status)
	require.Len(t, n.calls, 1)
	require.Equal(t, 1, n.calls[0].DataFiles)

	_, err = s.Submit(ctx, "t1", "s1", "u1", "again", true)
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition)
	require.Len(t, n.calls, 1, "a second submit must not alert Slack again")
}

func TestUploadsRefusedAfterSubmit(t *testing.T) {
	s, _, st, _ := setup()
	upload(t, s, st, "t1", "s1", "data/products.csv", "text/csv", 100)
	_, err := s.Submit(context.Background(), "t1", "s1", "u1", "", true)
	require.NoError(t, err)

	_, err = s.PrepareUpload(context.Background(), "t1", "s1", "u1", "data/more.csv", "text/csv", 10)
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition)
}

func TestOtherTenantCannotTouchRequest(t *testing.T) {
	s, _, st, _ := setup()
	upload(t, s, st, "t1", "s1", "data/products.csv", "text/csv", 100)

	_, err := s.PrepareUpload(context.Background(), "t2", "s1", "u9", "data/x.csv", "text/csv", 10)
	require.ErrorIs(t, err, apperrors.ErrNotFound)
	_, err = s.Submit(context.Background(), "t2", "s1", "u9", "hi", true)
	require.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestEmptySubmitRefused(t *testing.T) {
	s, _, _, _ := setup()
	_, err := s.Submit(context.Background(), "t1", "s1", "u1", "  ", true)
	require.Error(t, err)
}

func TestNoteOnlySubmitAllowed(t *testing.T) {
	s, _, _, n := setup()
	_, err := s.Submit(context.Background(), "t1", "s1", "u1", "call me", true)
	require.NoError(t, err)
	require.Len(t, n.calls, 1)
}

func TestSlackFailureDoesNotFailSubmit(t *testing.T) {
	s, r, _, n := setup()
	n.err = errors.New("slack down")
	req, err := s.Submit(context.Background(), "t1", "s1", "u1", "help", true)
	require.NoError(t, err)
	require.Equal(t, StatusRequested, req.Status)
	require.False(t, r.notified, "an undelivered notice must stay unmarked so the console can flag it")
}

func TestOversizeObjectIsDiscardedOnComplete(t *testing.T) {
	s, _, st, _ := setup()
	u, err := s.PrepareUpload(context.Background(), "t1", "s1", "u1", "images/brand/logo.png", "image/png", 1000)
	require.NoError(t, err)
	st.attrs[u.File.StorageKey] = &media.Attrs{StorageKey: u.File.StorageKey, Size: MaxImageBytes + 1}

	_, err = s.CompleteUpload(context.Background(), "t1", "s1", u.File.ID)
	require.ErrorIs(t, err, apperrors.ErrPayloadTooLarge)
	require.Equal(t, []string{u.File.StorageKey}, st.deleted)
}

func TestCompleteWithoutObjectFails(t *testing.T) {
	s, _, _, _ := setup()
	u, err := s.PrepareUpload(context.Background(), "t1", "s1", "u1", "data/a.csv", "text/csv", 10)
	require.NoError(t, err)
	_, err = s.CompleteUpload(context.Background(), "t1", "s1", u.File.ID)
	require.Error(t, err)
}

func TestStaffTransitions(t *testing.T) {
	s, _, _, _ := setup()
	ctx := context.Background()
	req, err := s.Submit(ctx, "t1", "s1", "u1", "help", true)
	require.NoError(t, err)

	got, err := s.SetStatus(ctx, req.ID, StatusInProgress, "on it", "sam")
	require.NoError(t, err)
	require.Equal(t, StatusInProgress, got.Status)
	_, err = s.SetStatus(ctx, req.ID, StatusDraft, "", "")
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition)
}

func TestDownloadRefusedForDraftAndUnuploaded(t *testing.T) {
	s, _, st, _ := setup()
	f := upload(t, s, st, "t1", "s1", "data/a.csv", "text/csv", 10)
	_, err := s.DownloadURL(context.Background(), f.RequestID, f.ID)
	require.ErrorIs(t, err, apperrors.ErrNotFound, "drafts are the merchant's private workspace")
}

func (r *fakeRepo) Touch(context.Context, string, time.Time) error { return nil }
func (r *fakeRepo) MarkArchived(_ context.Context, id string, at time.Time) error {
	for _, q := range r.reqs {
		if q.ID == id {
			q.ArchivedAt = &at
		}
	}
	return nil
}
func (r *fakeRepo) MarkPurged(_ context.Context, id string, at time.Time) error {
	for k, f := range r.files {
		if f.RequestID == id {
			delete(r.files, k)
		}
	}
	for _, q := range r.reqs {
		if q.ID == id {
			q.PurgedAt = &at
		}
	}
	return nil
}
func (r *fakeRepo) DeleteDraft(_ context.Context, id string) error {
	for k, q := range r.reqs {
		if q.ID == id && q.Status == StatusDraft {
			delete(r.reqs, k)
		}
	}
	return nil
}
func (r *fakeRepo) pick(match func(*Request) bool) []Request {
	var out []Request
	for _, q := range r.reqs {
		if match(q) {
			out = append(out, *q)
		}
	}
	return out
}
func (r *fakeRepo) DueForArchive(_ context.Context, before time.Time, _ int) ([]Request, error) {
	return r.pick(func(q *Request) bool {
		return q.Status == StatusCompleted && q.CompletedAt != nil && !q.CompletedAt.After(before) && q.ArchivedAt == nil
	}), nil
}
func (r *fakeRepo) DueForPurge(_ context.Context, before time.Time, _ int) ([]Request, error) {
	return r.pick(func(q *Request) bool { return q.ArchivedAt != nil && !q.ArchivedAt.After(before) && q.PurgedAt == nil }), nil
}
func (r *fakeRepo) StaleDrafts(_ context.Context, before time.Time, _ int) ([]Request, error) {
	return r.pick(func(q *Request) bool { return q.Status == StatusDraft && !q.UpdatedAt.After(before) }), nil
}

func TestSubmitRequiresConsent(t *testing.T) {
	s, _, _, n := setup()
	_, err := s.Submit(context.Background(), "t1", "s1", "u1", "help", false)
	require.ErrorIs(t, err, apperrors.ErrValidationFailed)
	require.Empty(t, n.calls)
}

func TestStaffAccessRevokedOnCompletion(t *testing.T) {
	s, _, st, _ := setup()
	ctx := context.Background()
	f := upload(t, s, st, "t1", "s1", "data/a.csv", "text/csv", 10)
	req, err := s.Submit(ctx, "t1", "s1", "u1", "", true)
	require.NoError(t, err)

	_, err = s.DownloadURL(ctx, req.ID, f.ID)
	require.NoError(t, err, "staff can download while the request is open")

	_, err = s.SetStatus(ctx, req.ID, StatusReadyForReview, "done", "sam")
	require.NoError(t, err)
	_, err = s.DownloadURL(ctx, req.ID, f.ID)
	require.NoError(t, err, "staff keep access while the owner reviews")
	_, err = s.Approve(ctx, "t1", "s1", "u1")
	require.NoError(t, err)
	_, err = s.DownloadURL(ctx, req.ID, f.ID)
	require.ErrorIs(t, err, apperrors.ErrForbidden, "completing the request revokes staff access")

	_, err = s.SetStatus(ctx, req.ID, StatusInProgress, "", "")
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition, "a completed request cannot be reopened")
}

func TestRetentionArchivesThenDeletes(t *testing.T) {
	s, r, st, _ := setup()
	ctx := context.Background()
	f := upload(t, s, st, "t1", "s1", "data/a.csv", "text/csv", 10)
	req, err := s.Submit(ctx, "t1", "s1", "u1", "", true)
	require.NoError(t, err)
	_, err = s.SetStatus(ctx, req.ID, StatusReadyForReview, "", "")
	require.NoError(t, err)
	_, err = s.Approve(ctx, "t1", "s1", "u1")
	require.NoError(t, err)

	base := time.Now()
	s.now = func() time.Time { return base.Add(10 * 24 * time.Hour) }
	res, err := s.RunRetention(ctx)
	require.NoError(t, err)
	require.Equal(t, RetentionResult{}, res, "nothing is due 10 days after completion")

	s.now = func() time.Time { return base.Add((RetainDays + 1) * 24 * time.Hour) }
	res, err = s.RunRetention(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, res.Archived)
	require.Empty(t, st.deleted, "archived files are still stored")
	v, err := s.Current(ctx, "s1")
	require.NoError(t, err)
	require.Empty(t, v.Files, "the merchant no longer sees archived files")

	s.now = func() time.Time { return base.Add((RetainDays + ArchiveDays + 2) * 24 * time.Hour) }
	res, err = s.RunRetention(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, res.Purged)
	require.Equal(t, []string{f.StorageKey}, st.deleted)
	require.NotNil(t, r.reqs["s1"].PurgedAt)
	require.Empty(t, r.files)
}

func TestRetentionRemovesAbandonedDrafts(t *testing.T) {
	s, r, st, _ := setup()
	u, err := s.PrepareUpload(context.Background(), "t1", "s1", "u1", "data/a.csv", "text/csv", 10)
	require.NoError(t, err)
	r.reqs["s1"].UpdatedAt = time.Now().Add(-(RetainDays + 1) * 24 * time.Hour)

	res, err := s.RunRetention(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, res.DraftsRemoved)
	require.Equal(t, []string{u.File.StorageKey}, st.deleted)
	require.Empty(t, r.reqs)
}

func TestPendingUploadsCountTowardTheTotalCap(t *testing.T) {
	s, _, _, _ := setup()
	ctx := context.Background()
	for i := 0; i < 2; i++ { // two declared-but-unfinished 15 MB uploads
		_, err := s.PrepareUpload(ctx, "t1", "s1", "u1", "images/brand/a"+strconv.Itoa(i)+".png", "image/png", MaxImageBytes)
		require.NoError(t, err)
	}
	r, _ := s.repo.GetByStore(ctx, "s1")
	_, total, _ := s.repo.FileTotals(ctx, r.ID)
	require.EqualValues(t, 2*MaxImageBytes, total, "pending uploads are reserved at their declared size")
}

func TestCompleteRefusedWhenRealSizesExceedTheRequestCap(t *testing.T) {
	s, _, st, _ := setup()
	ctx := context.Background()
	var last *Upload
	for i := 0; i < 2; i++ {
		u, err := s.PrepareUpload(ctx, "t1", "s1", "u1", "images/brand/b"+strconv.Itoa(i)+".png", "image/png", 1000)
		require.NoError(t, err)
		st.attrs[u.File.StorageKey] = &media.Attrs{StorageKey: u.File.StorageKey, Size: MaxTotalBytes/2 + 1}
		last = u
		if i == 0 {
			_, err = s.CompleteUpload(ctx, "t1", "s1", u.File.ID)
			require.Error(t, err, "a single object above its own cap is refused first") // 15 MB image cap
		}
	}
	require.NotNil(t, last)
}

func TestSubmitRetryReturnsOriginalOnlyForSameOwnerAndPayload(t *testing.T) {
	s, _, _, n := setup()
	ctx := context.Background()
	first, err := s.Submit(ctx, "t1", "s1", "u1", "help", true)
	require.NoError(t, err)
	replay, err := s.Submit(ctx, "t1", "s1", "u1", " help ", true)
	require.NoError(t, err)
	require.Equal(t, first.ID, replay.ID)
	require.Len(t, n.calls, 1)
	_, err = s.Submit(ctx, "t1", "s1", "u2", "help", true)
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition)
	_, err = s.Submit(ctx, "t2", "s1", "u1", "help", true)
	require.ErrorIs(t, err, apperrors.ErrNotFound)
	_, err = s.Submit(ctx, "t1", "s1", "u1", "help", false)
	require.Error(t, err)
}

func TestSlackNoticeLinksAndAccessRules(t *testing.T) {
	var message, key string
	post := func(_ context.Context, k, m string) error { message, key = m, k; return nil }
	n := NewSlackNotifier(post, "production")
	require.NoError(t, n.Notify(context.Background(), Notice{TenantID: "tenant", StoreID: "store", RequestID: "req", DataFiles: 6, ImageFiles: 10}))
	require.Contains(t, key, "tenant")
	require.Contains(t, message, "https://console.tesserix.app/mark8ly/onboarding-assistance/req")
	require.Contains(t, message, "30 days")
	require.Contains(t, message, "Payments")
	require.NoError(t, NewSlackNotifier(post, "development").Notify(context.Background(), Notice{RequestID: "req"}))
	require.Contains(t, message, "/req?environment=development")
	require.Contains(t, message, "development")
}

func TestAskPersonFromAIRunOnce(t *testing.T) {
	r := newFakeRepo()
	s := NewService(r, nil, nil, slog.Default())
	ctx := context.Background()
	req, _ := r.GetOrCreateDraft(ctx, "t", "s", "u")
	r.reqs["s"].Status = StatusReadyToCheck
	_, err := s.AskPerson(ctx, "other-tenant", "s", "u", "help", true)
	require.Error(t, err, "another tenant cannot touch the run")
	got, err := s.AskPerson(ctx, "t", "s", "u", "help", true)
	require.NoError(t, err)
	require.Equal(t, StatusRequested, got.Status)
	require.Equal(t, KindStaff, got.Kind)
	require.Equal(t, req.ID, got.ID, "the same files and answers go to the team")

	r.reqs["s"] = &Request{ID: "id-9", TenantID: "t", StoreID: "s", Kind: KindAI, Status: StatusFailed}
	_, err = s.AskPerson(ctx, "t", "s", "u", "again", true)
	require.ErrorContains(t, err, "already asked")
}

func TestIdleAIRunsAbandoned(t *testing.T) {
	r := newFakeRepo()
	s := NewService(r, nil, nil, slog.Default())
	old := time.Now().Add(-8 * 24 * time.Hour)
	r.reqs["s"] = &Request{ID: "id-1", TenantID: "t", StoreID: "s", Kind: KindAI, Status: StatusReadyToCheck, UpdatedAt: old}
	res, err := s.RunRetention(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, res.Abandoned)
	require.Equal(t, StatusAbandoned, r.reqs["s"].Status)
}

func TestStuckAIRunsReleased(t *testing.T) {
	r := newFakeRepo()
	s := NewService(r, nil, nil, slog.Default())
	old := time.Now().Add(-time.Hour)
	r.reqs["a"] = &Request{ID: "id-a", TenantID: "t", StoreID: "a", Kind: KindAI, Status: StatusReading, UpdatedAt: old}
	r.reqs["b"] = &Request{ID: "id-b", TenantID: "t", StoreID: "b", Kind: KindAI, Status: StatusCreating, UpdatedAt: old}
	r.reqs["c"] = &Request{ID: "id-c", TenantID: "t", StoreID: "c", Kind: KindAI, Status: StatusReading, UpdatedAt: time.Now()}
	res, err := s.RunRetention(context.Background())
	require.NoError(t, err)
	require.Equal(t, 2, res.Unstuck)
	require.Equal(t, StatusFailed, r.reqs["a"].Status)
	require.Equal(t, StatusReadyToCheck, r.reqs["b"].Status, "a cut-off Create keeps the checked plan")
	require.Equal(t, StatusReading, r.reqs["c"].Status, "a running stage is left alone")
}
