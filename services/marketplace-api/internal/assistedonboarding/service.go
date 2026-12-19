package assistedonboarding

import (
	"context"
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
	Note        string
}

// Notifier tells the Mark8ly team a request arrived.
type Notifier interface {
	Notify(ctx context.Context, n Notice) error
}

type Service struct {
	repo     Repository
	store    ObjectStore
	notifier Notifier
	log      *slog.Logger
	now      func() time.Time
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
	if attrs.Size <= 0 || attrs.Size > maxBytes {
		s.deleteBlob(ctx, f.StorageKey)
		_ = s.repo.DeleteFile(ctx, req.ID, f.ID)
		return nil, apperrors.PayloadTooLarge(f.RelativePath, attrs.Size)
	}
	// The real size may exceed what was declared; re-check the request total with it.
	if _, total, terr := s.repo.FileTotals(ctx, req.ID); terr != nil {
		return nil, terr
	} else if total-f.SizeBytes+attrs.Size > MaxTotalBytes {
		s.deleteBlob(ctx, f.StorageKey)
		_ = s.repo.DeleteFile(ctx, req.ID, f.ID)
		return nil, apperrors.PayloadTooLarge(f.RelativePath, attrs.Size)
	}
	if err := s.repo.MarkUploaded(ctx, f.ID, attrs.Size); err != nil {
		return nil, err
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
	req, err := s.draftFor(ctx, tenantID, storeID, userID)
	if err != nil {
		return nil, err
	}
	files, err := s.repo.ListFiles(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	var data, images int
	for _, f := range files {
		if f.UploadedAt == nil {
			continue
		}
		if strings.HasPrefix(f.RelativePath, "data/") {
			data++
		} else {
			images++
		}
	}
	if data+images == 0 && note == "" {
		return nil, apperrors.ValidationFailed("files", "upload at least one file or add a note")
	}
	at := s.now().UTC()
	ok, err := s.repo.Submit(ctx, req.ID, note, TemplateVersion, userID, at)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperrors.InvalidTransition("assisted_onboarding", StatusRequested, StatusDraft)
	}
	req.Status, req.MerchantNote, req.TemplateVersion, req.RequestedAt, req.ConsentAt = StatusRequested, note, TemplateVersion, &at, &at
	s.notify(ctx, req, data, images)
	return req, nil
}

// notify is best-effort: the console queue is the source of truth.
func (s *Service) notify(ctx context.Context, req *Request, data, images int) {
	if s.notifier == nil {
		return
	}
	info, err := s.repo.StoreInfo(ctx, req.StoreID)
	if err != nil {
		s.log.Warn("assisted onboarding: store lookup for notice failed", "request_id", req.ID, "err", err)
	}
	err = s.notifier.Notify(ctx, Notice{
		RequestID: req.ID, TenantID: req.TenantID, StoreName: info.Name, StoreSlug: info.Slug,
		CountryCode: info.CountryCode, DataFiles: data, ImageFiles: images, Note: req.MerchantNote,
	})
	if err != nil {
		s.log.Warn("assisted onboarding: notice failed", "request_id", req.ID, "err", err)
		return
	}
	if err := s.repo.MarkSlackNotified(ctx, req.ID, s.now().UTC()); err != nil {
		s.log.Warn("assisted onboarding: marking notice sent failed", "request_id", req.ID, "err", err)
	}
}

func (s *Service) deleteBlob(ctx context.Context, key string) {
	if d, ok := s.store.(blobDeleter); ok {
		if err := d.Delete(ctx, key); err != nil {
			s.log.Warn("assisted onboarding: blob delete failed", "key", key, "err", err)
		}
	}
}

// --- operator side ---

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

var staffTransitions = map[string][]string{
	StatusRequested:  {StatusInProgress, StatusCompleted},
	StatusInProgress: {StatusCompleted, StatusRequested},
}

// SetStatus applies a staff transition together with the note and assignee.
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
	return s.repo.GetByID(ctx, id)
}

// RetentionResult counts what one retention pass did.
type RetentionResult struct{ Archived, Purged, DraftsRemoved int }

const retentionBatch = 100

// RunRetention archives completed requests after RetainDays and deletes their
// files ArchiveDays later; abandoned drafts go after RetainDays of inactivity.
func (s *Service) RunRetention(ctx context.Context) (RetentionResult, error) {
	var out RetentionResult
	now := s.now().UTC()
	day := 24 * time.Hour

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
				s.log.Info("assisted onboarding: retention pass", "archived", res.Archived, "purged", res.Purged, "drafts_removed", res.DraftsRemoved)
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
