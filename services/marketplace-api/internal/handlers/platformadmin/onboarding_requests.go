package platformadmin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// OnboardingRequestService is the part of assistedonboarding.Service the console needs.
type OnboardingRequestService interface {
	List(ctx context.Context, status string, page, limit int) ([]assistedonboarding.Summary, int64, error)
	AIUsageTotals(ctx context.Context, since time.Time) (assistedonboarding.AIUsageTotals, error)
	Detail(ctx context.Context, id string) (*assistedonboarding.View, *assistedonboarding.StoreInfo, error)
	DownloadURL(ctx context.Context, requestID, fileID string) (*assistedonboarding.Download, error)
	SetStatus(ctx context.Context, id, to, staffNote, assignee string) (*assistedonboarding.Request, error)
	AIRunsLeft(ctx context.Context, storeID string) (int, error)
	GrantAIRuns(ctx context.Context, requestID string, runs int, by, note string) (*assistedonboarding.Request, int, error)
}

// OnboardingRequestsHandler serves the console's assisted-onboarding queue.
type OnboardingRequestsHandler struct {
	svc     OnboardingRequestService
	emitter *audit.Emitter
	logger  *slog.Logger
}

func NewOnboardingRequestsHandler(svc OnboardingRequestService, em *audit.Emitter, logger *slog.Logger) *OnboardingRequestsHandler {
	return &OnboardingRequestsHandler{svc: svc, emitter: em, logger: logger}
}

// Register mounts the metadata reads always; downloads and the status write need an audit emitter.
func (h *OnboardingRequestsHandler) Register(g *gin.RouterGroup) {
	g.GET("/admin/onboarding-requests", h.List)
	g.GET("/admin/onboarding-requests/ai-usage", h.AIUsage)
	g.GET("/admin/onboarding-requests/:id", h.Get)
	if h.emitter == nil {
		return
	}
	g.GET("/admin/onboarding-requests/:id/files/:fileId/download", h.Download)
	g.POST("/admin/onboarding-requests/:id/status", h.SetStatus)
	g.POST("/admin/onboarding-requests/:id/ai-runs", h.GrantAIRuns)
}

type onboardingRequestRow struct {
	ID            string  `json:"id"`
	TenantID      string  `json:"tenant_id"`
	StoreID       string  `json:"store_id"`
	StoreName     string  `json:"store_name"`
	StoreSlug     string  `json:"store_slug"`
	CountryCode   string  `json:"country_code"`
	Status        string  `json:"status"`
	Assignee      string  `json:"assignee"`
	UploadedFiles int     `json:"uploaded_files"`
	SlackNotified bool    `json:"slack_notified"`
	RequestedAt   *string `json:"requested_at"`
	Kind          string  `json:"kind"`
	// AIUsage is what the run's AI calls cost (estimate); absent for staff requests and runs from before tracking.
	AIUsage *assistedonboarding.AIUsage `json:"ai_usage,omitempty"`
}

type onboardingFileRow struct {
	ID           string `json:"id"`
	RelativePath string `json:"relative_path"`
	ContentType  string `json:"content_type"`
	SizeBytes    int64  `json:"size_bytes"`
	Uploaded     bool   `json:"uploaded"`
}

func rfc3339(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// List handles GET /admin/onboarding-requests.
func (h *OnboardingRequestsHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	rows, total, err := h.svc.List(c.Request.Context(), c.Query("status"), page, limit)
	if err != nil {
		h.fail(c, err)
		return
	}
	out := make([]onboardingRequestRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, onboardingRequestRow{
			ID: r.ID, TenantID: r.TenantID, StoreID: r.StoreID, StoreName: r.StoreName, StoreSlug: r.StoreSlug,
			CountryCode: r.CountryCode, Status: r.Status, Assignee: r.Assignee, UploadedFiles: r.UploadedFiles,
			SlackNotified: r.SlackNotifiedAt != nil, RequestedAt: rfc3339(r.RequestedAt), Kind: r.Kind, AIUsage: r.AI.Usage,
		})
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 25
	}
	c.JSON(http.StatusOK, gin.H{"data": out, "pagination": pagination{Page: page, Limit: limit, Total: total}})
}

// Get handles GET /admin/onboarding-requests/:id.
func (h *OnboardingRequestsHandler) Get(c *gin.Context) {
	v, info, err := h.svc.Detail(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	files := make([]onboardingFileRow, 0, len(v.Files))
	for _, f := range v.Files {
		files = append(files, onboardingFileRow{ID: f.ID, RelativePath: f.RelativePath, ContentType: f.ContentType,
			SizeBytes: f.SizeBytes, Uploaded: f.UploadedAt != nil})
	}
	r := v.Request
	left, err := h.svc.AIRunsLeft(c.Request.Context(), r.StoreID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"ai_runs_left": left,
		"id":           r.ID, "tenant_id": r.TenantID, "store_id": r.StoreID, "status": r.Status,
		"store_name": info.Name, "store_slug": info.Slug, "country_code": info.CountryCode,
		"merchant_note": r.MerchantNote, "staff_note": r.StaffNote, "assignee": r.Assignee,
		"template_version": r.TemplateVersion, "consent_at": rfc3339(r.ConsentAt), "consent_by": r.ConsentBy,
		"completed_at": rfc3339(r.CompletedAt), "files_archived": r.ArchivedAt != nil, "files_deleted": r.PurgedAt != nil,
		"access_revoked": r.Status == "completed", "requested_at": rfc3339(r.RequestedAt),
		"slack_notified": r.SlackNotifiedAt != nil, "files": files,
		"review_requested_at": rfc3339(r.ReviewRequestedAt), "auto_approve_at": rfc3339(r.AutoApproveAt()),
		"change_requests":    append([]assistedonboarding.ChangeRequest{}, r.ChangeRequests...),
		"change_rounds_used": len(r.ChangeRequests), "change_rounds_allowed": assistedonboarding.MaxChangeRounds,
		"kind": r.Kind, "ai_usage": r.AI.Usage,
	}})
}

// AIUsage handles GET /admin/onboarding-requests/ai-usage?days=N (default 30, at most 90): AI setup spend across stores.
func (h *OnboardingRequestsHandler) AIUsage(c *gin.Context) {
	days, _ := strconv.Atoi(c.Query("days"))
	if days < 1 {
		days = 30
	}
	days = min(days, 90)
	t, err := h.svc.AIUsageTotals(c.Request.Context(), time.Now().UTC().AddDate(0, 0, -days))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"days": days, "since": t.Since.Format(time.RFC3339), "runs": t.Runs, "stores": t.Stores,
		"calls": t.Calls, "input_tokens": t.InputTokens, "output_tokens": t.OutputTokens, "usd": t.USD}})
}

// Download handles GET /admin/onboarding-requests/:id/files/:fileId/download.
func (h *OnboardingRequestsHandler) Download(c *gin.Context) {
	d, err := h.svc.DownloadURL(c.Request.Context(), c.Param("id"), c.Param("fileId"))
	if err != nil {
		h.fail(c, err)
		return
	}
	// Download links are minted per operator action, so each one is audited.
	if err := h.audit(c, d.Request, "assisted_onboarding.file_downloaded", map[string]any{"path": d.File.RelativePath}); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "audit_unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"url": d.URL, "expires_at": d.ExpiresAt.UTC().Format(time.RFC3339), "relative_path": d.File.RelativePath,
	}})
}

type onboardingStatusBody struct {
	Status    string `json:"status" binding:"required"`
	StaffNote string `json:"staff_note"`
	Assignee  string `json:"assignee"`
}

// SetStatus handles POST /admin/onboarding-requests/:id/status.
func (h *OnboardingRequestsHandler) SetStatus(c *gin.Context) {
	var body onboardingStatusBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "message": "status is required"})
		return
	}
	req, err := h.svc.SetStatus(c.Request.Context(), c.Param("id"), body.Status, body.StaffNote, body.Assignee)
	if err != nil {
		h.fail(c, err)
		return
	}
	if err := h.audit(c, *req, "assisted_onboarding.status_changed", map[string]any{"status": req.Status}); err != nil {
		// The transition already committed. Do not invite the operator to repeat it.
		slog.Error("assisted onboarding status audit failed", "request_id", req.ID)
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"id": req.ID, "status": req.Status}})
}

type grantAIRunsBody struct {
	Runs int    `json:"runs" binding:"required"`
	Note string `json:"note"`
}

// GrantAIRuns handles POST /admin/onboarding-requests/:id/ai-runs: more AI runs for the request's store.
func (h *OnboardingRequestsHandler) GrantAIRuns(c *gin.Context) {
	var body grantAIRunsBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "message": "runs is required"})
		return
	}
	by := c.GetString(CtxOperatorID)
	req, left, err := h.svc.GrantAIRuns(c.Request.Context(), c.Param("id"), body.Runs, by, body.Note)
	if err != nil {
		h.fail(c, err)
		return
	}
	if err := h.audit(c, *req, "assisted_onboarding.ai_runs_granted", map[string]any{"runs": body.Runs, "note": body.Note}); err != nil {
		// The grant already committed. Do not invite the operator to repeat it.
		slog.Error("assisted onboarding ai runs audit failed", "request_id", req.ID)
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"id": req.ID, "ai_runs_left": left}})
}

func (h *OnboardingRequestsHandler) audit(c *gin.Context, r assistedonboarding.Request, action string, meta map[string]any) error {
	tenant, err := uuid.Parse(r.TenantID)
	if err != nil || tenant == uuid.Nil {
		return ErrMissingTenant
	}
	store, err := uuid.Parse(r.StoreID)
	if err != nil || store == uuid.Nil {
		return errors.New("missing store for assisted onboarding audit")
	}
	meta["request_id"] = r.ID
	return h.emitter.EmitSync(c, audit.Event{TenantID: tenant,
		Action: action, ResourceType: "assisted_onboarding_request", ResourceID: r.ID,
		StoreID: store, Metadata: meta,
	})
}

func (h *OnboardingRequestsHandler) fail(c *gin.Context, err error) {
	var ae *apperrors.Error
	if errors.As(err, &ae) {
		status := http.StatusInternalServerError
		switch ae.Code {
		case apperrors.CodeNotFound:
			status = http.StatusNotFound
		case apperrors.CodeForbidden:
			status = http.StatusForbidden
		case apperrors.CodeInvalidTransition:
			status = http.StatusConflict
		case apperrors.CodeValidationFailed:
			status = http.StatusUnprocessableEntity
		}
		if status != http.StatusInternalServerError {
			c.JSON(status, gin.H{"error": string(ae.Code), "message": ae.Message})
			return
		}
	}
	if h.logger != nil {
		h.logger.Error("platform onboarding requests", "err", err)
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": "could not complete the request"})
}
