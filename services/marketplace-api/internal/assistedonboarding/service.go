package assistedonboarding

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mark8ly/marketplace-api/internal/media"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// TemplateVersion is stamped on each request so staff know which CSV layout it follows.
const TemplateVersion = "2026-12"

// ConsentVersion identifies the acknowledgement text the merchant agreed to.
const ConsentVersion = "2026-12"

// Retention: files stay RetainDays after completion (staff access already revoked),
// then ArchiveDays more as an archive, then are deleted. Drafts follow the same RetainDays.
const (
	RetainDays  = 30
	ArchiveDays = 30
)

const (
	uploadURLTTL   = 15 * time.Minute
	downloadURLTTL = 10 * time.Minute
)

// ObjectStore is the private-bucket capability the service needs.
type ObjectStore interface {
	Verify(ctx context.Context, key string) (*media.Attrs, error)
	SignedUploadURL(ctx context.Context, key, contentType string, expires time.Duration) (string, time.Time, error)
	SignedReadURL(ctx context.Context, key string, expires time.Duration) (string, time.Time, error)
}

type blobDeleter interface {
	Delete(ctx context.Context, key string) error
}

// Notice is what staff learn when a request is submitted.
type Notice struct {
	RequestID   string
	TenantID    string
	StoreName   string
	StoreSlug   string
	CountryCode string
	DataFiles   int
	ImageFiles  int
	StoreID     string
	Attempt     int
}

// Notifier tells the Mark8ly team a request arrived.
type Notifier interface {
	Notify(ctx context.Context, n Notice) error
}

// Owner emails about the review.
const (
	MailReviewReady  = "review_ready"
	MailAutoApproved = "auto_approved"
	// MailSetupLink sends the owner the link to set up the store from files (asked for in the app).
	MailSetupLink = "setup_link"
)

// EmailSetupLink emails the store owner the link to set up the store from their files.
func (s *Service) EmailSetupLink(ctx context.Context, tenantID, storeID string) {
	s.mailOwner(ctx, MailSetupLink, &Request{TenantID: tenantID, StoreID: storeID})
}

// OwnerMailer emails the store owner. Best effort: it logs its own failures.
type OwnerMailer interface {
	MailOwner(ctx context.Context, kind string, r Request)
}

type Service struct {
	repo     Repository
	store    ObjectStore
	notifier Notifier
	mailer   OwnerMailer
	log      *slog.Logger
	now      func() time.Time
}

// WithOwnerMail emails the owner when a setup is ready for review or auto-approved.
func (s *Service) WithOwnerMail(m OwnerMailer) *Service {
	s.mailer = m
	return s
}

func (s *Service) mailOwner(ctx context.Context, kind string, r *Request) {
	if s.mailer != nil && r != nil {
		s.mailer.MailOwner(ctx, kind, *r)
	}
}

// NewService builds the service; notifier may be nil when Slack is not configured.
func NewService(repo Repository, store ObjectStore, notifier Notifier, log *slog.Logger) *Service {
	return &Service{repo: repo, store: store, notifier: notifier, log: log, now: time.Now}
}

// View is a request with its files; Request is nil before anything is uploaded.
type View struct {
	Request *Request
	Files   []File
}

// Upload is a presigned destination for one file.
type Upload struct {
	File      File
	URL       string
	ExpiresAt time.Time
}

func (s *Service) Current(ctx context.Context, storeID string) (*View, error) {
	req, err := s.repo.GetByStore(ctx, storeID)
	if err != nil || req == nil {
		return &View{}, err
	}
	if req.ArchivedAt != nil || req.PurgedAt != nil {
		return &View{Request: req}, nil
	}
	files, err := s.repo.ListFiles(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return &View{Request: req, Files: files}, nil
}

func (s *Service) draftFor(ctx context.Context, tenantID, storeID, userID string) (*Request, error) {
	req, err := s.repo.GetOrCreateDraft(ctx, tenantID, storeID, userID)
	if err != nil {
		return nil, err
	}
	if req.TenantID != tenantID {
		return nil, apperrors.NotFound("assisted_onboarding")
	}
	if req.Status != StatusDraft {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, StatusDraft)
	}
	return req, nil
}

// PrepareUpload registers a path and returns a presigned PUT for it.
func (s *Service) PrepareUpload(ctx context.Context, tenantID, storeID, userID, rel, contentType string, size int64) (*Upload, error) {
	maxBytes, err := ValidatePath(rel, contentType)
	if err != nil {
		return nil, err
	}
	if size <= 0 || size > maxBytes {
		return nil, apperrors.PayloadTooLarge(rel, size)
	}
	req, err := s.draftFor(ctx, tenantID, storeID, userID)
	if err != nil {
		return nil, err
	}
	_ = s.repo.Touch(ctx, req.ID, s.now().UTC())
	count, total, err := s.repo.FileTotals(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	// Totals include pending uploads at their declared size, so parallel prepares cannot slip past the cap.
	if count >= MaxFiles || total+size > MaxTotalBytes {
		return nil, apperrors.ValidationFailed("files", "this request has reached its file or size limit")
	}
	f := File{RequestID: req.ID, RelativePath: rel, ContentType: contentType, SizeBytes: size, StorageKey: StorageKey(tenantID, req.ID, rel)}
	if err := s.repo.UpsertFile(ctx, &f); err != nil {
		return nil, err
	}
	url, exp, err := s.store.SignedUploadURL(ctx, f.StorageKey, contentType, uploadURLTTL)
	if err != nil {
		return nil, fmt.Errorf("assistedonboarding: sign upload: %w", err)
	}
	return &Upload{File: f, URL: url, ExpiresAt: exp}, nil
}

// CompleteUpload confirms the object landed and is within its size cap.
func (s *Service) CompleteUpload(ctx context.Context, tenantID, storeID, fileID string) (*File, error) {
	req, err := s.ownedDraft(ctx, tenantID, storeID)
	if err != nil {
		return nil, err
	}
	f, err := s.repo.GetFile(ctx, req.ID, fileID)
	if err != nil {
		return nil, err
	}
	attrs, err := s.store.Verify(ctx, f.StorageKey)
	if err != nil {
		return nil, apperrors.UploadNotFound(f.RelativePath)
	}
	maxBytes, err := ValidatePath(f.RelativePath, f.ContentType)
	if err != nil {
		return nil, err
	}
	if attrs.Size <= 0 {
		s.deleteBlob(ctx, f.StorageKey)
		_ = s.repo.DeleteFile(ctx, req.ID, f.ID)
		return nil, apperrors.ValidationFailed("file", f.RelativePath+" is empty or did not finish uploading; try it again")
	}
	if attrs.Size > maxBytes {
		s.deleteBlob(ctx, f.StorageKey)
		_ = s.repo.DeleteFile(ctx, req.ID, f.ID)
		return nil, apperrors.PayloadTooLarge(f.RelativePath, attrs.Size)
	}
	// Atomic with the total check: the real size may exceed what was declared.
	fits, err := s.repo.MarkUploaded(ctx, req.ID, f.ID, attrs.Size, MaxTotalBytes)
	if err != nil {
		return nil, err
	}
	if !fits {
		s.deleteBlob(ctx, f.StorageKey)
		_ = s.repo.DeleteFile(ctx, req.ID, f.ID)
		return nil, apperrors.PayloadTooLarge(f.RelativePath, attrs.Size)
	}
	f.SizeBytes = attrs.Size
	return f, nil
}

func (s *Service) RemoveFile(ctx context.Context, tenantID, storeID, fileID string) error {
	req, err := s.ownedDraft(ctx, tenantID, storeID)
	if err != nil {
		return err
	}
	f, err := s.repo.GetFile(ctx, req.ID, fileID)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteFile(ctx, req.ID, f.ID); err != nil {
		return err
	}
	s.deleteBlob(ctx, f.StorageKey)
	return nil
}

func (s *Service) ownedDraft(ctx context.Context, tenantID, storeID string) (*Request, error) {
	req, err := s.repo.GetByStore(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if req == nil || req.TenantID != tenantID {
		return nil, apperrors.NotFound("assisted_onboarding")
	}
	if req.Status != StatusDraft {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, StatusDraft)
	}
	return req, nil
}

// Submit sends the request to the team exactly once per store.
func (s *Service) Submit(ctx context.Context, tenantID, storeID, userID, note string, consent bool) (*Request, error) {
	if !consent {
		return nil, apperrors.ValidationFailed("consent", "you must confirm that Mark8ly staff may access and download these files")
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxNoteRunes {
		return nil, apperrors.ValidationFailed("note", "note is too long")
	}
	req, err := s.repo.GetOrCreateDraft(ctx, tenantID, storeID, userID)
	if err != nil {
		return nil, err
	}
	if req.TenantID != tenantID || req.StoreID != storeID {
		return nil, apperrors.NotFound("assisted_onboarding")
	}
	if req.Status != StatusDraft {
		return replay(req, userID, note)
	}
	files, err := s.repo.ListFiles(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if note == "" {
		uploaded := false
		for _, f := range files {
			if f.UploadedAt != nil {
				uploaded = true
				break
			}
		}
		if !uploaded {
			return nil, apperrors.ValidationFailed("files", "upload at least one file or add a note")
		}
	}
	at := s.now().UTC()
	ok, err := s.repo.Submit(ctx, *req, note, TemplateVersion, userID, at)
	if errors.Is(err, ErrAlreadyAsked) {
		return nil, alreadyAsked()
	}
	if err != nil {
		return nil, err
	}
	if !ok {
		// A concurrent submit may have committed while we checked the uploads.
		current, err := s.repo.GetByID(ctx, req.ID)
		if err != nil {
			return nil, err
		}
		if current.TenantID != tenantID || current.StoreID != storeID {
			return nil, apperrors.NotFound("assisted_onboarding")
		}
		return replay(current, userID, note)
	}
	req.Status, req.MerchantNote, req.TemplateVersion, req.RequestedAt, req.ConsentAt = StatusRequested, note, TemplateVersion, &at, &at
	req.ConsentBy, req.ConsentVersion = userID, ConsentVersion
	s.deliver(ctx, req.ID)
	return req, nil
}

// The one-per-store draft UUID identifies the operation even after a lost response.
func replay(req *Request, userID, note string) (*Request, error) {
	if req.RequestedAt != nil && req.ConsentBy == userID && req.MerchantNote == note && req.ConsentVersion == ConsentVersion {
		return req, nil
	}
	return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, StatusDraft)
}

func (s *Service) deleteBlob(ctx context.Context, key string) {
	if d, ok := s.store.(blobDeleter); ok {
		if err := d.Delete(ctx, key); err != nil {
			s.log.Warn("assisted onboarding: blob delete failed", "key", key, "err", err)
		}
	}
}

// --- operator side ---

// AIUsageTotals is AI setup spend since a time, across all stores.
func (s *Service) AIUsageTotals(ctx context.Context, since time.Time) (AIUsageTotals, error) {
	return s.repo.AIUsageTotals(ctx, since)
}

func (s *Service) List(ctx context.Context, status string, page, limit int) ([]Summary, int64, error) {
	if limit < 1 || limit > 100 {
		limit = 25
	}
	if page < 1 {
		page = 1
	}
	return s.repo.List(ctx, status, limit, (page-1)*limit)
}

func (s *Service) Detail(ctx context.Context, id string) (*View, *StoreInfo, error) {
	req, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if req.Status == StatusDraft {
		return nil, nil, apperrors.NotFound("assisted_onboarding")
	}
	var files []File
	if req.PurgedAt == nil {
		if files, err = s.repo.ListFiles(ctx, req.ID); err != nil {
			return nil, nil, err
		}
	}
	info, err := s.repo.StoreInfo(ctx, req.StoreID)
	if err != nil {
		return nil, nil, err
	}
	return &View{Request: req, Files: files}, &info, nil
}

// Download is a short-lived read link for one uploaded file.
type Download struct {
	Request   Request
	File      File
	URL       string
	ExpiresAt time.Time
}

// DownloadURL mints a short-lived read link for one uploaded file.
func (s *Service) DownloadURL(ctx context.Context, requestID, fileID string) (*Download, error) {
	req, err := s.repo.GetByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if req.Status == StatusDraft {
		return nil, apperrors.NotFound("assisted_onboarding")
	}
	if req.Status == StatusCompleted || req.ArchivedAt != nil || req.PurgedAt != nil {
		return nil, apperrors.Forbidden()
	}
	f, err := s.repo.GetFile(ctx, req.ID, fileID)
	if err != nil {
		return nil, err
	}
	if f.UploadedAt == nil {
		return nil, apperrors.NotFound("assisted_onboarding_file")
	}
	url, exp, err := s.store.SignedReadURL(ctx, f.StorageKey, downloadURLTTL)
	if err != nil {
		return nil, fmt.Errorf("assistedonboarding: sign download: %w", err)
	}
	return &Download{Request: *req, File: *f, URL: url, ExpiresAt: exp}, nil
}

// Staff never complete a request: the owner approves it, or it is approved after AutoApproveDays.
var staffTransitions = map[string][]string{
	StatusRequested:        {StatusInProgress, StatusReadyForReview},
	StatusInProgress:       {StatusReadyForReview, StatusRequested},
	StatusChangesRequested: {StatusInProgress, StatusReadyForReview},
}

// SetStatus applies a staff transition together with the note and assignee.
// AIRunsLeft is how many more AI runs a store can use.
func (s *Service) AIRunsLeft(ctx context.Context, storeID string) (int, error) {
	return s.repo.AIRunsLeft(ctx, storeID)
}

// GrantAIRuns gives the request's store more AI runs (1 to 10) and returns the request for the audit trail.
func (s *Service) GrantAIRuns(ctx context.Context, requestID string, runs int, by, note string) (*Request, int, error) {
	if runs < 1 || runs > 10 {
		return nil, 0, apperrors.ValidationFailed("runs", "grant 1 to 10 runs")
	}
	if utf8.RuneCountInString(note) > MaxNoteRunes {
		return nil, 0, apperrors.ValidationFailed("note", "value is too long")
	}
	req, err := s.repo.GetByID(ctx, requestID)
	if err != nil {
		return nil, 0, err
	}
	if err := s.repo.GrantAIRuns(ctx, req.TenantID, req.StoreID, runs, by, note); err != nil {
		return nil, 0, err
	}
	left, err := s.repo.AIRunsLeft(ctx, req.StoreID)
	return req, left, err
}

func (s *Service) SetStatus(ctx context.Context, id, to, staffNote, assignee string) (*Request, error) {
	for _, v := range []string{staffNote, assignee} {
		if utf8.RuneCountInString(v) > MaxNoteRunes {
			return nil, apperrors.ValidationFailed("note", "value is too long")
		}
	}
	req, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !contains(staffTransitions[req.Status], to) {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, to)
	}
	ok, err := s.repo.UpdateStaff(ctx, id, req.Status, to, strings.TrimSpace(staffNote), strings.TrimSpace(assignee))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, to)
	}
	out, err := s.repo.GetByID(ctx, id)
	if err == nil && to == StatusReadyForReview {
		s.mailOwner(ctx, MailReviewReady, out)
	}
	return out, err
}

// reviewable loads the store's request for its owner; it must be awaiting review.
func (s *Service) reviewable(ctx context.Context, tenantID, storeID string) (*Request, error) {
	req, err := s.repo.GetByStore(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if req == nil || req.TenantID != tenantID || req.StoreID != storeID {
		return nil, apperrors.NotFound("assisted_onboarding")
	}
	if req.Status != StatusReadyForReview {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, StatusCompleted)
	}
	return req, nil
}

// Approve completes the request for its owner: staff file access ends and retention starts.
func (s *Service) Approve(ctx context.Context, tenantID, storeID, userID string) (*Request, error) {
	req, err := s.reviewable(ctx, tenantID, storeID)
	if err != nil {
		return nil, err
	}
	return s.review(ctx, *req, StatusCompleted, nil, userID)
}

// RequestChanges sends the setup back to staff with the owner's note, at most MaxChangeRounds times.
func (s *Service) RequestChanges(ctx context.Context, tenantID, storeID, userID, note string) (*Request, error) {
	note = strings.TrimSpace(note)
	if note == "" || utf8.RuneCountInString(note) > MaxChangeNoteRunes {
		return nil, apperrors.ValidationFailed("note", fmt.Sprintf("describe the changes in 1 to %d characters", MaxChangeNoteRunes))
	}
	req, err := s.reviewable(ctx, tenantID, storeID)
	if err != nil {
		return nil, err
	}
	if len(req.ChangeRequests) >= MaxChangeRounds {
		return nil, apperrors.ChangeRoundsExhausted(MaxChangeRounds)
	}
	return s.review(ctx, *req, StatusChangesRequested, &ChangeRequest{Note: note, At: s.now().UTC()}, userID)
}

// review applies an owner (or, with an empty actor, system) decision; a lost race reports the current state.
func (s *Service) review(ctx context.Context, req Request, to string, change *ChangeRequest, actor string) (*Request, error) {
	ok, err := s.repo.Review(ctx, req, to, change, actor, s.now().UTC())
	if err != nil {
		return nil, err
	}
	if !ok {
		current, err := s.repo.GetByID(ctx, req.ID)
		if err != nil {
			return nil, err
		}
		if change != nil && current.Status == StatusReadyForReview && len(current.ChangeRequests) >= MaxChangeRounds {
			return nil, apperrors.ChangeRoundsExhausted(MaxChangeRounds)
		}
		return nil, apperrors.InvalidTransition("assisted_onboarding", current.Status, to)
	}
	return s.repo.GetByID(ctx, req.ID)
}

// RetentionResult counts what one retention pass did.
type RetentionResult struct{ AutoApproved, Unstuck, Abandoned, Archived, Purged, DraftsRemoved int }

const retentionBatch = 100

// RunRetention approves reviews left unanswered for AutoApproveDays, archives completed requests after RetainDays and deletes their
// files ArchiveDays later; abandoned drafts go after RetainDays of inactivity.
func (s *Service) RunRetention(ctx context.Context) (RetentionResult, error) {
	var out RetentionResult
	now := s.now().UTC()
	day := 24 * time.Hour

	waiting, err := s.repo.DueForAutoApprove(ctx, now.Add(-AutoApproveDays*day), retentionBatch)
	if err != nil {
		return out, err
	}
	for _, r := range waiting {
		done, err := s.review(ctx, r, StatusCompleted, nil, "")
		if err != nil {
			// The owner answered meanwhile; their decision stands.
			s.log.Warn("assisted onboarding: auto-approve skipped", "request_id", r.ID, "err", err)
			continue
		}
		out.AutoApproved++
		s.mailOwner(ctx, MailAutoApproved, done)
	}

	// A stage cut off by a restart: reading fails (retry), creating goes back to the check step.
	stuck, err := s.repo.IdleAIRuns(ctx, []string{StatusReading, StatusCreating}, now.Add(-StuckAfter), retentionBatch)
	if err != nil {
		return out, err
	}
	for _, r := range stuck {
		st, to := r.AI, StatusFailed
		st.Progress, st.Error = "", "This took too long. Try again, or ask a person."
		if r.Status == StatusCreating {
			to, st.Error = StatusReadyToCheck, "Creating your store stopped part way. Create again to finish; nothing is added twice."
		}
		if ok, err := s.repo.UpdateAI(ctx, r.ID, []string{r.Status}, to, st); err != nil {
			return out, err
		} else if ok {
			out.Unstuck++
		}
	}

	idle, err := s.repo.IdleAIRuns(ctx, []string{StatusReadyToCheck, StatusFailed}, now.Add(-AbandonDays*day), retentionBatch)
	if err != nil {
		return out, err
	}
	for _, r := range idle {
		if ok, err := s.repo.UpdateAI(ctx, r.ID, []string{StatusReadyToCheck, StatusFailed}, StatusAbandoned, r.AI); err != nil {
			return out, err
		} else if ok {
			out.Abandoned++
		}
	}

	due, err := s.repo.DueForArchive(ctx, now.Add(-RetainDays*day), retentionBatch)
	if err != nil {
		return out, err
	}
	for _, r := range due {
		if err := s.repo.MarkArchived(ctx, r.ID, now); err != nil {
			return out, err
		}
		out.Archived++
	}

	purge, err := s.repo.DueForPurge(ctx, now.Add(-ArchiveDays*day), retentionBatch)
	if err != nil {
		return out, err
	}
	for _, r := range purge {
		if s.removeBlobs(ctx, r.ID) {
			if err := s.repo.MarkPurged(ctx, r.ID, now); err != nil {
				return out, err
			}
			out.Purged++
		}
	}

	stale, err := s.repo.StaleDrafts(ctx, now.Add(-RetainDays*day), retentionBatch)
	if err != nil {
		return out, err
	}
	for _, r := range stale {
		if s.removeBlobs(ctx, r.ID) {
			if err := s.repo.DeleteDraft(ctx, r.ID); err != nil {
				return out, err
			}
			out.DraftsRemoved++
		}
	}
	return out, nil
}

// removeBlobs deletes every object of a request; false means keep the rows and retry next pass.
func (s *Service) removeBlobs(ctx context.Context, requestID string) bool {
	d, ok := s.store.(blobDeleter)
	if !ok {
		s.log.Warn("assisted onboarding: store cannot delete objects, retention skipped", "request_id", requestID)
		return false
	}
	files, err := s.repo.ListFiles(ctx, requestID)
	if err != nil {
		s.log.Warn("assisted onboarding: listing files for removal failed", "request_id", requestID, "err", err)
		return false
	}
	for _, f := range files {
		if err := d.Delete(ctx, f.StorageKey); err != nil {
			s.log.Warn("assisted onboarding: object delete failed", "request_id", requestID, "err", err)
			return false
		}
	}
	return true
}

// StartRetentionWorker runs RunRetention on an interval until ctx ends.
func (s *Service) StartRetentionWorker(ctx context.Context, every time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			if res, err := s.RunRetention(ctx); err != nil {
				s.log.Error("assisted onboarding: retention pass failed", "err", err)
			} else if res != (RetentionResult{}) {
				s.log.Info("assisted onboarding: retention pass", "auto_approved", res.AutoApproved, "archived", res.Archived, "purged", res.Purged, "drafts_removed", res.DraftsRemoved)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return done
}

func alreadyAsked() error {
	return apperrors.New(apperrors.CodeInvalidTransition, "you have already asked our team to set up this store once")
}

// openAI returns the store's open AI run, scoped to the tenant.
func (s *Service) openAI(ctx context.Context, tenantID, storeID string, states ...string) (*Request, error) {
	req, err := s.repo.GetByStore(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if req == nil || req.TenantID != tenantID || req.Kind != KindAI {
		return nil, apperrors.NotFound("assisted_onboarding")
	}
	for _, st := range states {
		if req.Status == st {
			return req, nil
		}
	}
	return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, "")
}

// AskPerson hands an AI run (its files and answers) to the Mark8ly team as a
// staff request. A store can do this once.
func (s *Service) AskPerson(ctx context.Context, tenantID, storeID, userID, note string, consent bool) (*Request, error) {
	if !consent {
		return nil, apperrors.ValidationFailed("consent", "you must confirm that Mark8ly staff may access and download these files")
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxNoteRunes {
		return nil, apperrors.ValidationFailed("note", "note is too long")
	}
	req, err := s.openAI(ctx, tenantID, storeID, StatusDraft, StatusReadyToCheck, StatusFailed)
	if err != nil {
		return nil, err
	}
	at := s.now().UTC()
	ok, err := s.repo.ToStaff(ctx, req.ID, []string{StatusDraft, StatusReadyToCheck, StatusFailed}, note, userID, at)
	if errors.Is(err, ErrAlreadyAsked) {
		return nil, alreadyAsked()
	}
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, StatusRequested)
	}
	s.deliver(ctx, req.ID)
	return s.repo.GetByID(ctx, req.ID)
}

// StartOver closes an AI run waiting on the seller so a new one can begin; its
// files follow the normal retention.
func (s *Service) StartOver(ctx context.Context, tenantID, storeID string) error {
	req, err := s.openAI(ctx, tenantID, storeID, StatusReadyToCheck, StatusFailed)
	if err != nil {
		return err
	}
	if _, err := s.repo.UpdateAI(ctx, req.ID, []string{StatusReadyToCheck, StatusFailed}, StatusAbandoned, req.AI); err != nil {
		return err
	}
	return nil
}
