package assistedonboarding

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mark8ly/onboard"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// StoreInfo is the store detail an operator notice needs.
type StoreInfo struct {
	Name        string
	Slug        string
	CountryCode string
	Currency    string
	// Warehouses are the store's own, default first: AI setup puts stock there when the files give no address.
	Warehouses []onboard.Warehouse
}

// Repository is the persistence contract for assistance requests.
type Repository interface {
	GetByStore(ctx context.Context, storeID string) (*Request, error)
	GetByID(ctx context.Context, id string) (*Request, error)
	GetOrCreateDraft(ctx context.Context, tenantID, storeID, userID string) (*Request, error)
	ListFiles(ctx context.Context, requestID string) ([]File, error)
	FileTotals(ctx context.Context, requestID string) (count int, bytes int64, err error)
	UpsertFile(ctx context.Context, f *File) error
	GetFile(ctx context.Context, requestID, fileID string) (*File, error)
	// MarkUploaded records the real size atomically; false means it would push the request past maxTotal.
	MarkUploaded(ctx context.Context, requestID, fileID string, size, maxTotal int64) (bool, error)
	DeleteFile(ctx context.Context, requestID, fileID string) error
	// Submit moves draft to requested; false means it was no longer a draft.
	Submit(ctx context.Context, req Request, note, templateVersion, consentBy string, at time.Time) (bool, error)
	Touch(ctx context.Context, requestID string, at time.Time) error
	// StartAI moves a draft to reading as an AI run, recording consent; false means it was no longer a draft.
	StartAI(ctx context.Context, req Request, consentBy string, at time.Time, st AIState) (bool, error)
	// UpdateAI moves an AI run from one of from to to with new state; false means the state moved on.
	UpdateAI(ctx context.Context, id string, from []string, to string, st AIState) (bool, error)
	// CountAIRuns counts AI runs (and retries of failed runs) started for the store since the given time.
	CountAIRuns(ctx context.Context, storeID string, since time.Time) (int64, error)
	// AIRunsLeft is the store's runs for life plus staff grants, less runs that reached Check.
	AIRunsLeft(ctx context.Context, storeID string) (int, error)
	// AIConsentedAt is when the store last agreed, on a finished AI run, to the current AI consent; nil if never.
	AIConsentedAt(ctx context.Context, storeID string) (*time.Time, error)
	// GrantAIRuns gives a store more AI runs (staff only, from the console).
	GrantAIRuns(ctx context.Context, tenantID, storeID string, runs int, by, note string) error
	// CountTenantAIRuns is CountAIRuns across every store of the tenant.
	CountTenantAIRuns(ctx context.Context, tenantID string, since time.Time) (int64, error)
	// ToStaff turns an open AI run into a staff request; ErrAlreadyAsked if the store already asked once.
	ToStaff(ctx context.Context, id string, from []string, note, consentBy string, at time.Time) (bool, error)
	// IdleAIRuns lists AI runs in one of the statuses, untouched since before the given time.
	IdleAIRuns(ctx context.Context, statuses []string, before time.Time, limit int) ([]Request, error)
	// DueForArchive, DueForPurge and StaleDrafts feed the retention worker.
	DueForArchive(ctx context.Context, completedBefore time.Time, limit int) ([]Request, error)
	DueForPurge(ctx context.Context, archivedBefore time.Time, limit int) ([]Request, error)
	StaleDrafts(ctx context.Context, touchedBefore time.Time, limit int) ([]Request, error)
	MarkArchived(ctx context.Context, requestID string, at time.Time) error
	// MarkPurged drops the file rows and stamps the request; DeleteDraft removes an abandoned draft.
	MarkPurged(ctx context.Context, requestID string, at time.Time) error
	DeleteDraft(ctx context.Context, requestID string) error
	ClaimNotice(ctx context.Context, requestID string) (*Notice, error)
	FinishNotice(ctx context.Context, notice Notice, delivered bool) error
	StoreInfo(ctx context.Context, storeID string) (StoreInfo, error)
	List(ctx context.Context, status string, limit, offset int) ([]Summary, int64, error)
	AIUsageTotals(ctx context.Context, since time.Time) (AIUsageTotals, error)
	UpdateStaff(ctx context.Context, id, from, to, staffNote, assignee string) (bool, error)
	// Review applies an owner decision from ready_for_review with its audit row; an empty actor is the system.
	// change appends a note and must keep the request within MaxChangeRounds. False means the state moved on.
	Review(ctx context.Context, req Request, to string, change *ChangeRequest, actor string, at time.Time) (bool, error)
	DueForAutoApprove(ctx context.Context, reviewRequestedBefore time.Time, limit int) ([]Request, error)
}

type gormRepository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository { return &gormRepository{db: db} }

func (r *gormRepository) first(ctx context.Context, dest any, query string, args ...any) error {
	err := r.db.WithContext(ctx).Where(query, args...).First(dest).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperrors.NotFound("assisted_onboarding")
	}
	if err != nil {
		return fmt.Errorf("assistedonboarding: read: %w", err)
	}
	return nil
}

func (r *gormRepository) GetByStore(ctx context.Context, storeID string) (*Request, error) {
	var req Request
	// The open request if there is one, otherwise the newest.
	err := r.db.WithContext(ctx).Where("store_id = ?", storeID).
		Order("(status NOT IN ('completed', 'abandoned') AND archived_at IS NULL AND purged_at IS NULL) DESC, created_at DESC").
		First(&req).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("assistedonboarding: read: %w", err)
	}
	return &req, nil
}

func (r *gormRepository) GetByID(ctx context.Context, id string) (*Request, error) {
	var req Request
	if err := r.first(ctx, &req, "id = ?", id); err != nil {
		return nil, err
	}
	return &req, nil
}

func (r *gormRepository) GetOrCreateDraft(ctx context.Context, tenantID, storeID, userID string) (*Request, error) {
	// A conflict on the open-request index means the store already has one; return it.
	req := Request{TenantID: tenantID, StoreID: storeID, RequestedBy: userID, Status: StatusDraft, Kind: KindAI, ChangeRequests: []ChangeRequest{}}
	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&req).Error
	if err != nil {
		return nil, fmt.Errorf("assistedonboarding: create draft: %w", err)
	}
	return r.GetByStore(ctx, storeID)
}

func (r *gormRepository) ListFiles(ctx context.Context, requestID string) ([]File, error) {
	var files []File
	err := r.db.WithContext(ctx).Where("request_id = ?", requestID).Order("relative_path").Find(&files).Error
	if err != nil {
		return nil, fmt.Errorf("assistedonboarding: list files: %w", err)
	}
	return files, nil
}

func (r *gormRepository) FileTotals(ctx context.Context, requestID string) (int, int64, error) {
	var row struct {
		N     int
		Bytes int64
	}
	err := r.db.WithContext(ctx).Raw(
		`SELECT COUNT(*) AS n, COALESCE(SUM(size_bytes), 0) AS bytes
		   FROM assisted_onboarding_files WHERE request_id = ?`, requestID).Scan(&row).Error
	if err != nil {
		return 0, 0, fmt.Errorf("assistedonboarding: totals: %w", err)
	}
	return row.N, row.Bytes, nil
}

// UpsertFile re-opens an existing path so a re-upload replaces the object.
func (r *gormRepository) UpsertFile(ctx context.Context, f *File) error {
	err := r.db.WithContext(ctx).Clauses(
		clause.OnConflict{
			Columns:   []clause.Column{{Name: "request_id"}, {Name: "relative_path"}},
			DoUpdates: clause.Assignments(map[string]any{"content_type": f.ContentType, "size_bytes": f.SizeBytes, "uploaded_at": nil}),
		},
		clause.Returning{},
	).Create(f).Error
	if err != nil {
		return fmt.Errorf("assistedonboarding: upsert file: %w", err)
	}
	return nil
}

func (r *gormRepository) GetFile(ctx context.Context, requestID, fileID string) (*File, error) {
	var f File
	if err := r.first(ctx, &f, "request_id = ? AND id = ?", requestID, fileID); err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *gormRepository) MarkUploaded(ctx context.Context, requestID, fileID string, size, maxTotal int64) (bool, error) {
	var ok bool
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialises completions of one request so the total check and the write cannot interleave.
		if err := tx.Exec(`SELECT 1 FROM assisted_onboarding_requests WHERE id = ? FOR UPDATE`, requestID).Error; err != nil {
			return err
		}
		res := tx.Exec(`UPDATE assisted_onboarding_files SET size_bytes = ?, uploaded_at = now()
			WHERE id = ? AND request_id = ?
			  AND (SELECT COALESCE(SUM(size_bytes), 0) FROM assisted_onboarding_files WHERE request_id = ? AND id <> ?) + ? <= ?`,
			size, fileID, requestID, requestID, fileID, size, maxTotal)
		ok = res.RowsAffected == 1
		return res.Error
	})
	if err != nil {
		return false, fmt.Errorf("assistedonboarding: mark uploaded: %w", err)
	}
	return ok, nil
}

func (r *gormRepository) DeleteFile(ctx context.Context, requestID, fileID string) error {
	err := r.db.WithContext(ctx).Where("request_id = ? AND id = ?", requestID, fileID).Delete(&File{}).Error
	if err != nil {
		return fmt.Errorf("assistedonboarding: delete file: %w", err)
	}
	return nil
}

func (r *gormRepository) Submit(ctx context.Context, req Request, note, templateVersion, consentBy string, at time.Time) (bool, error) {
	res := r.db.WithContext(ctx).Model(&Request{}).
		Where("id = ? AND tenant_id = ? AND store_id = ? AND status = ?", req.ID, req.TenantID, req.StoreID, StatusDraft).
		Updates(map[string]any{
			"status": StatusRequested, "kind": KindStaff, "merchant_note": note, "template_version": templateVersion,
			"requested_at": at, "updated_at": at,
			"consent_at": at, "consent_by": consentBy, "consent_version": ConsentVersion,
		})
	if isUniqueViolation(res.Error) {
		return false, ErrAlreadyAsked
	}
	if res.Error != nil {
		return false, fmt.Errorf("assistedonboarding: submit: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *gormRepository) StoreInfo(ctx context.Context, storeID string) (StoreInfo, error) {
	var info StoreInfo
	err := r.db.WithContext(ctx).Raw(
		`SELECT name, slug, country_code, currency_code FROM stores WHERE id = ?`, storeID).Row().Scan(&info.Name, &info.Slug, &info.CountryCode, &info.Currency)
	if err != nil {
		return StoreInfo{}, fmt.Errorf("assistedonboarding: store info: %w", err)
	}
	err = r.db.WithContext(ctx).Raw(
		`SELECT name, line1, line2, city, region, postal_code AS postcode, country_code AS country, COALESCE(contact_person, '') AS contact, phone
		   FROM warehouses WHERE store_id = ? AND archived_at IS NULL ORDER BY is_default DESC, priority, created_at`, storeID).Scan(&info.Warehouses).Error
	if err != nil {
		return StoreInfo{}, fmt.Errorf("assistedonboarding: store warehouses: %w", err)
	}
	return info, nil
}

func (r *gormRepository) List(ctx context.Context, status string, limit, offset int) ([]Summary, int64, error) {
	q := r.db.WithContext(ctx).Table("assisted_onboarding_requests r").
		Where("r.status <> ?", StatusDraft)
	if status != "" {
		q = q.Where("r.status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("assistedonboarding: count: %w", err)
	}
	var rows []Summary
	err := q.Select(`r.*, s.name AS store_name, s.slug AS store_slug, s.country_code AS country_code,
		(SELECT COUNT(*) FROM assisted_onboarding_files f WHERE f.request_id = r.id AND f.uploaded_at IS NOT NULL) AS uploaded_files`).
		Joins("JOIN stores s ON s.id = r.store_id").
		Order("r.requested_at DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("assistedonboarding: list: %w", err)
	}
	return rows, total, nil
}

func (r *gormRepository) AIUsageTotals(ctx context.Context, since time.Time) (AIUsageTotals, error) {
	t := AIUsageTotals{Since: since}
	err := r.db.WithContext(ctx).Raw(`SELECT COUNT(*), COUNT(DISTINCT store_id),
		COALESCE(SUM((ai_state->'usage'->>'calls')::int), 0), COALESCE(SUM((ai_state->'usage'->>'input_tokens')::bigint), 0),
		COALESCE(SUM((ai_state->'usage'->>'output_tokens')::bigint), 0), COALESCE(SUM((ai_state->'usage'->>'usd')::numeric), 0)::float8
		FROM assisted_onboarding_requests WHERE kind = ? AND ai_state->'usage' IS NOT NULL AND requested_at >= ?`, KindAI, since).
		Row().Scan(&t.Runs, &t.Stores, &t.Calls, &t.InputTokens, &t.OutputTokens, &t.USD)
	if err != nil {
		return t, fmt.Errorf("assistedonboarding: ai usage totals: %w", err)
	}
	return t, nil
}

func (r *gormRepository) UpdateStaff(ctx context.Context, id, from, to, staffNote, assignee string) (bool, error) {
	now := time.Now().UTC()
	fields := map[string]any{"status": to, "staff_note": staffNote, "assignee": assignee, "updated_at": now}
	if to == StatusReadyForReview {
		fields["review_requested_at"] = now
	}
	res := r.db.WithContext(ctx).Model(&Request{}).Where("id = ? AND status = ?", id, from).Updates(fields)
	if res.Error != nil {
		return false, fmt.Errorf("assistedonboarding: update: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *gormRepository) Touch(ctx context.Context, requestID string, at time.Time) error {
	return r.db.WithContext(ctx).Model(&Request{}).Where("id = ?", requestID).Update("updated_at", at).Error
}

func (r *gormRepository) due(ctx context.Context, where string, arg time.Time, limit int) ([]Request, error) {
	var rows []Request
	err := r.db.WithContext(ctx).Where(where, arg).Order("updated_at").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("assistedonboarding: retention query: %w", err)
	}
	return rows, nil
}

func (r *gormRepository) DueForArchive(ctx context.Context, before time.Time, limit int) ([]Request, error) {
	return r.due(ctx, "status IN ('completed', 'abandoned') AND completed_at <= ? AND archived_at IS NULL", before, limit)
}

func (r *gormRepository) DueForPurge(ctx context.Context, before time.Time, limit int) ([]Request, error) {
	return r.due(ctx, "archived_at <= ? AND purged_at IS NULL", before, limit)
}

func (r *gormRepository) StaleDrafts(ctx context.Context, before time.Time, limit int) ([]Request, error) {
	return r.due(ctx, "status = 'draft' AND updated_at <= ?", before, limit)
}

func (r *gormRepository) MarkArchived(ctx context.Context, requestID string, at time.Time) error {
	return r.db.WithContext(ctx).Model(&Request{}).Where("id = ? AND archived_at IS NULL", requestID).
		Updates(map[string]any{"archived_at": at, "updated_at": at}).Error
}

func (r *gormRepository) MarkPurged(ctx context.Context, requestID string, at time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("request_id = ?", requestID).Delete(&File{}).Error; err != nil {
			return err
		}
		// Keep only what the daily limit, the staff cost view and the Done screen read; drop file-derived text.
		keep := gorm.Expr(`CASE WHEN ai_state IS NULL THEN NULL ELSE jsonb_strip_nulls(jsonb_build_object(
			'usage', ai_state->'usage', 'retries', ai_state->'retries', 'report', ai_state->'report')) END`)
		return tx.Model(&Request{}).Where("id = ?", requestID).
			Updates(map[string]any{"purged_at": at, "updated_at": at, "ai_state": keep}).Error
	})
}

func (r *gormRepository) DeleteDraft(ctx context.Context, requestID string) error {
	return r.db.WithContext(ctx).Where("id = ? AND status = ?", requestID, StatusDraft).Delete(&Request{}).Error
}

var reviewActions = map[string]string{
	StatusCompleted:        "assisted_onboarding.approved",
	StatusChangesRequested: "assisted_onboarding.changes_requested",
}

func (r *gormRepository) Review(ctx context.Context, req Request, to string, change *ChangeRequest, actor string, at time.Time) (bool, error) {
	action, ok := reviewActions[to]
	if !ok {
		return false, fmt.Errorf("assistedonboarding: review to %q", to)
	}
	actorType := "user"
	var actorID *string // audit_logs.actor_user_id is a UUID; other identities stay out of it
	if _, err := uuid.Parse(actor); err == nil {
		actorID = &actor
	}
	if actor == "" {
		actorType, action = "system", "assisted_onboarding.auto_approved"
	}
	var applied bool
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&Request{}).Where("id = ? AND tenant_id = ? AND store_id = ? AND status = ?",
			req.ID, req.TenantID, req.StoreID, StatusReadyForReview)
		fields := map[string]any{"status": to, "updated_at": at}
		if to == StatusCompleted {
			fields["completed_at"] = at
		}
		if change != nil {
			q = q.Where("jsonb_array_length(change_requests) < ?", MaxChangeRounds)
			item, err := json.Marshal([]ChangeRequest{*change})
			if err != nil {
				return err
			}
			fields["change_requests"] = gorm.Expr("change_requests || ?::jsonb", string(item))
		}
		res := q.Updates(fields)
		if res.Error != nil || res.RowsAffected != 1 {
			return res.Error
		}
		applied = true
		// The note stays on the request only, as the merchant note does on submission.
		return tx.Exec(`INSERT INTO audit_logs(tenant_id, store_id, actor_type, actor_user_id, action, resource_type, resource_id, metadata, created_at)
			VALUES (?, ?, ?, ?::uuid, ?, 'assisted_onboarding_request', ?, jsonb_build_object('from', ?::text, 'to', ?::text, 'change_round',
			        (SELECT jsonb_array_length(change_requests) FROM assisted_onboarding_requests WHERE id = ?)), ?)`,
			req.TenantID, req.StoreID, actorType, actorID, action, req.ID, StatusReadyForReview, to, req.ID, at).Error
	})
	if err != nil {
		return false, fmt.Errorf("assistedonboarding: review: %w", err)
	}
	return applied, nil
}

func (r *gormRepository) DueForAutoApprove(ctx context.Context, before time.Time, limit int) ([]Request, error) {
	return r.due(ctx, "status = 'ready_for_review' AND review_requested_at <= ?", before, limit)
}

func (r *gormRepository) StartAI(ctx context.Context, req Request, consentBy string, at time.Time, st AIState) (bool, error) {
	res := r.db.WithContext(ctx).Model(&Request{}).
		Where("id = ? AND tenant_id = ? AND store_id = ? AND status IN ?", req.ID, req.TenantID, req.StoreID, []string{StatusDraft, StatusFailed}).
		Updates(map[string]any{
			"status": StatusReading, "kind": KindAI, "ai_state": st, "template_version": TemplateVersion,
			"requested_at": at, "updated_at": at, "consent_at": at, "consent_by": consentBy, "consent_version": AIConsentVersion,
		})
	if res.Error != nil {
		return false, fmt.Errorf("assistedonboarding: start ai: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *gormRepository) UpdateAI(ctx context.Context, id string, from []string, to string, st AIState) (bool, error) {
	fields := map[string]any{"status": to, "ai_state": st, "updated_at": time.Now().UTC()}
	if to == StatusReadyToCheck {
		// A run counts toward the store's runs once it reaches Check; the first time only.
		fields["ai_counted_at"] = gorm.Expr("COALESCE(ai_counted_at, ?)", fields["updated_at"])
	}
	if to == StatusCompleted || to == StatusAbandoned {
		fields["completed_at"] = fields["updated_at"]
	}
	res := r.db.WithContext(ctx).Model(&Request{}).Where("id = ? AND kind = ? AND status IN ?", id, KindAI, from).Updates(fields)
	if res.Error != nil {
		return false, fmt.Errorf("assistedonboarding: update ai: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *gormRepository) CountAIRuns(ctx context.Context, storeID string, since time.Time) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Raw(`SELECT COALESCE(SUM(1 + COALESCE((ai_state->>'retries')::int, 0)), 0)
		FROM assisted_onboarding_requests WHERE store_id = ? AND kind = ? AND requested_at >= ?`, storeID, KindAI, since).Scan(&n).Error
	if err != nil {
		return 0, fmt.Errorf("assistedonboarding: count ai runs: %w", err)
	}
	return n, nil
}

func (r *gormRepository) AIConsentedAt(ctx context.Context, storeID string) (*time.Time, error) {
	var at sql.NullTime
	err := r.db.WithContext(ctx).Raw(`SELECT MAX(consent_at) FROM assisted_onboarding_requests
		WHERE store_id = ? AND kind = ? AND status = ? AND consent_version = ?`, storeID, KindAI, StatusCompleted, AIConsentVersion).Scan(&at).Error
	if err != nil {
		return nil, fmt.Errorf("assistedonboarding: ai consent: %w", err)
	}
	if !at.Valid {
		return nil, nil
	}
	return &at.Time, nil
}

func (r *gormRepository) AIRunsLeft(ctx context.Context, storeID string) (int, error) {
	var left int
	err := r.db.WithContext(ctx).Raw(`SELECT ? + COALESCE((SELECT SUM(runs) FROM assisted_onboarding_ai_grants WHERE store_id = ?), 0)
		- (SELECT COUNT(*) FROM assisted_onboarding_requests WHERE store_id = ? AND ai_counted_at IS NOT NULL)`,
		MaxAIRunsPerStore, storeID, storeID).Scan(&left).Error
	if err != nil {
		return 0, fmt.Errorf("assistedonboarding: ai runs left: %w", err)
	}
	return max(left, 0), nil
}

func (r *gormRepository) GrantAIRuns(ctx context.Context, tenantID, storeID string, runs int, by, note string) error {
	err := r.db.WithContext(ctx).Exec(`INSERT INTO assisted_onboarding_ai_grants (tenant_id, store_id, runs, granted_by, note) VALUES (?, ?, ?, ?, ?)`,
		tenantID, storeID, runs, by, note).Error
	if err != nil {
		return fmt.Errorf("assistedonboarding: grant ai runs: %w", err)
	}
	return nil
}

func (r *gormRepository) CountTenantAIRuns(ctx context.Context, tenantID string, since time.Time) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Raw(`SELECT COALESCE(SUM(1 + COALESCE((ai_state->>'retries')::int, 0)), 0)
		FROM assisted_onboarding_requests WHERE tenant_id = ? AND kind = ? AND requested_at >= ?`, tenantID, KindAI, since).Scan(&n).Error
	if err != nil {
		return 0, fmt.Errorf("assistedonboarding: count tenant ai runs: %w", err)
	}
	return n, nil
}

func (r *gormRepository) ToStaff(ctx context.Context, id string, from []string, note, consentBy string, at time.Time) (bool, error) {
	res := r.db.WithContext(ctx).Model(&Request{}).Where("id = ? AND kind = ? AND status IN ?", id, KindAI, from).
		Updates(map[string]any{
			"status": StatusRequested, "kind": KindStaff, "merchant_note": note, "template_version": TemplateVersion,
			"requested_at": at, "updated_at": at, "consent_at": at, "consent_by": consentBy, "consent_version": ConsentVersion,
		})
	if isUniqueViolation(res.Error) {
		return false, ErrAlreadyAsked
	}
	if res.Error != nil {
		return false, fmt.Errorf("assistedonboarding: ask a person: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *gormRepository) IdleAIRuns(ctx context.Context, statuses []string, before time.Time, limit int) ([]Request, error) {
	var out []Request
	err := r.db.WithContext(ctx).Where("kind = 'ai' AND status IN ? AND updated_at <= ?", statuses, before).
		Order("updated_at").Limit(limit).Find(&out).Error
	return out, err
}

// isUniqueViolation matches Postgres SQLSTATE 23505 in the shapes GORM and pgx return.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "SQLSTATE 23505") || strings.Contains(msg, "duplicate key value")
}
