package admin

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/aisetup"
	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
	"github.com/mark8ly/onboard"
)

// AssistedOnboardingHandler serves the merchant half of assisted onboarding.
type AssistedOnboardingHandler struct {
	svc    *assistedonboarding.Service
	ai     *aisetup.Runner // nil: AI setup off
	logger *slog.Logger
}

// WithAI turns on the AI setup routes.
func (h *AssistedOnboardingHandler) WithAI(r *aisetup.Runner) *AssistedOnboardingHandler {
	h.ai = r
	return h
}

func NewAssistedOnboardingHandler(svc *assistedonboarding.Service, logger *slog.Logger) *AssistedOnboardingHandler {
	return &AssistedOnboardingHandler{svc: svc, logger: logger}
}

type assistedFileResponse struct {
	ID           string     `json:"id"`
	RelativePath string     `json:"relative_path"`
	ContentType  string     `json:"content_type"`
	SizeBytes    int64      `json:"size_bytes"`
	UploadedAt   *time.Time `json:"uploaded_at,omitempty"`
}

type assistedRequestResponse struct {
	ID     string `json:"id,omitempty"`
	Status string `json:"status"`
	// Kind is "ai" (the seller runs it) or "staff" (our team does it); AIEnabled says whether AI setup can start.
	Kind      string `json:"kind,omitempty"`
	AIEnabled bool   `json:"ai_enabled"`
	// AIRunsLeft is how many more AI runs the store can use (a run counts once it reaches Check).
	AIRunsLeft *int `json:"ai_runs_left,omitempty"`
	// AIConsentedAt is when the seller agreed to AI reading on a finished run; a later run reuses it.
	AIConsentedAt *time.Time                  `json:"ai_consented_at,omitempty"`
	AI            *assistedonboarding.AIState `json:"ai,omitempty"`
	Note          string                      `json:"note"`
	RequestedAt   *time.Time                  `json:"requested_at,omitempty"`
	CompletedAt   *time.Time                  `json:"completed_at,omitempty"`
	// FilesRemovedAt is when the uploaded files will be deleted, once the request is completed.
	FilesRemovedAt *time.Time             `json:"files_removed_at,omitempty"`
	FilesArchived  bool                   `json:"files_archived"`
	FilesDeleted   bool                   `json:"files_deleted"`
	Files          []assistedFileResponse `json:"files"`
	// Owner review: change notes so far, rounds left, and when an unanswered review approves itself.
	ReviewRequestedAt   *time.Time                         `json:"review_requested_at,omitempty"`
	AutoApproveAt       *time.Time                         `json:"auto_approve_at,omitempty"`
	ChangeRequests      []assistedonboarding.ChangeRequest `json:"change_requests"`
	ChangeRoundsUsed    int                                `json:"change_rounds_used"`
	ChangeRoundsAllowed int                                `json:"change_rounds_allowed"`
}

func toAssistedFile(f assistedonboarding.File) assistedFileResponse {
	return assistedFileResponse{ID: f.ID, RelativePath: f.RelativePath, ContentType: f.ContentType, SizeBytes: f.SizeBytes, UploadedAt: f.UploadedAt}
}

func toAssistedRequest(req *assistedonboarding.Request, files []assistedonboarding.File) assistedRequestResponse {
	out := assistedRequestResponse{
		ID: req.ID, Status: req.Status, Kind: req.Kind, Note: req.MerchantNote, RequestedAt: req.RequestedAt, CompletedAt: req.CompletedAt,
		FilesArchived: req.ArchivedAt != nil, FilesDeleted: req.PurgedAt != nil, Files: []assistedFileResponse{},
		ReviewRequestedAt: req.ReviewRequestedAt, AutoApproveAt: req.AutoApproveAt(),
		ChangeRequests: append([]assistedonboarding.ChangeRequest{}, req.ChangeRequests...), ChangeRoundsUsed: len(req.ChangeRequests),
		ChangeRoundsAllowed: assistedonboarding.MaxChangeRounds,
	}
	if req.Kind == assistedonboarding.KindAI {
		ai := req.AI
		out.AI = &ai
	}
	if req.CompletedAt != nil {
		gone := req.CompletedAt.AddDate(0, 0, assistedonboarding.RetainDays+assistedonboarding.ArchiveDays)
		out.FilesRemovedAt = &gone
	}
	for _, f := range files {
		out.Files = append(out.Files, toAssistedFile(f))
	}
	return out
}

// Get handles GET /admin/stores/:storeId/assisted-onboarding.
func (h *AssistedOnboardingHandler) Get(c *gin.Context) {
	v, err := h.svc.Current(c.Request.Context(), c.Param("storeId"))
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	var out assistedRequestResponse
	if v.Request == nil || v.Request.TenantID != c.GetString("tenant_id") {
		out = assistedRequestResponse{Status: "none", Files: []assistedFileResponse{},
			ChangeRequests: []assistedonboarding.ChangeRequest{}, ChangeRoundsAllowed: assistedonboarding.MaxChangeRounds}
	} else {
		out = toAssistedRequest(v.Request, v.Files)
	}
	out.AIEnabled = h.ai.Enabled()
	if out.AIEnabled {
		left, err := h.ai.RunsLeft(c.Request.Context(), c.Param("storeId"))
		if err != nil {
			RespondErr(c, err, h.logger)
			return
		}
		out.AIRunsLeft = &left
		if out.AIConsentedAt, err = h.ai.ConsentedAt(c.Request.Context(), c.Param("storeId")); err != nil {
			RespondErr(c, err, h.logger)
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

// MobileStatus handles GET (mobile) .../assisted-onboarding/status: just enough for the app's
// status card. No files, plan or prices go to the app.
func (h *AssistedOnboardingHandler) MobileStatus(c *gin.Context) {
	v, err := h.svc.Current(c.Request.Context(), c.Param("storeId"))
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	out := gin.H{"status": "none", "kind": "", "ai_enabled": h.ai.Enabled(), "open": false}
	if r := v.Request; r != nil && r.TenantID == c.GetString("tenant_id") {
		out["status"], out["kind"] = r.Status, r.Kind
		switch r.Status {
		case assistedonboarding.StatusDraft, assistedonboarding.StatusCompleted, assistedonboarding.StatusAbandoned:
		default:
			out["open"] = true
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

// EmailLink handles POST (mobile) .../assisted-onboarding/email-link: setting up from files
// needs a computer, so the app emails the owner the link.
func (h *AssistedOnboardingHandler) EmailLink(c *gin.Context) {
	h.svc.EmailSetupLink(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"))
	c.Status(http.StatusNoContent)
}

type assistedUploadBody struct {
	Path        string `json:"path" binding:"required"`
	ContentType string `json:"content_type" binding:"required"`
	SizeBytes   int64  `json:"size_bytes" binding:"required"`
}

// PrepareUpload handles POST /admin/stores/:storeId/assisted-onboarding/uploads.
func (h *AssistedOnboardingHandler) PrepareUpload(c *gin.Context) {
	var body assistedUploadBody
	if err := c.ShouldBindJSON(&body); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", "path, content_type and size_bytes are required"), h.logger)
		return
	}
	up, err := h.svc.PrepareUpload(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"),
		c.GetString("user_id"), body.Path, body.ContentType, body.SizeBytes)
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{
		"file": toAssistedFile(up.File), "upload_url": up.URL, "expires_at": up.ExpiresAt,
	}})
}

// CompleteUpload handles POST .../uploads/:fileId/complete.
func (h *AssistedOnboardingHandler) CompleteUpload(c *gin.Context) {
	storeID := c.Param("storeId")
	f, err := h.svc.CompleteUpload(c.Request.Context(), c.GetString("tenant_id"), storeID, c.Param("fileId"))
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toAssistedFile(*f)})
}

// RemoveFile handles DELETE .../files/:fileId.
func (h *AssistedOnboardingHandler) RemoveFile(c *gin.Context) {
	storeID := c.Param("storeId")
	if err := h.svc.RemoveFile(c.Request.Context(), c.GetString("tenant_id"), storeID, c.Param("fileId")); err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	c.Status(http.StatusNoContent)
}

type assistedSubmitBody struct {
	Note    string `json:"note"`
	Consent bool   `json:"consent"`
}

// Submit handles POST .../assisted-onboarding/submit.
func (h *AssistedOnboardingHandler) Submit(c *gin.Context) {
	var body assistedSubmitBody
	if err := c.ShouldBindJSON(&body); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", "invalid JSON"), h.logger)
		return
	}
	req, err := h.svc.Submit(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"), c.GetString("user_id"), body.Note, body.Consent)
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toAssistedRequest(req, nil)})
}

// Approve handles POST .../assisted-onboarding/approve. Tenant, store and user come from the session only.
func (h *AssistedOnboardingHandler) Approve(c *gin.Context) {
	req, err := h.svc.Approve(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"), c.GetString("user_id"))
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toAssistedRequest(req, nil)})
}

type assistedChangesBody struct {
	Note string `json:"note"`
}

// RequestChanges handles POST .../assisted-onboarding/request-changes.
func (h *AssistedOnboardingHandler) RequestChanges(c *gin.Context) {
	var body assistedChangesBody
	if err := c.ShouldBindJSON(&body); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", "invalid JSON"), h.logger)
		return
	}
	req, err := h.svc.RequestChanges(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"), c.GetString("user_id"), body.Note)
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toAssistedRequest(req, nil)})
}

func (h *AssistedOnboardingHandler) reply(c *gin.Context, req *assistedonboarding.Request, err error) {
	if err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	out := toAssistedRequest(req, nil)
	out.AIEnabled = h.ai.Enabled()
	c.JSON(http.StatusOK, gin.H{"data": out})
}

type aiStartBody struct {
	Consent bool                     `json:"consent"`
	About   assistedonboarding.About `json:"about"`
}

// StartAI handles POST .../assisted-onboarding/ai/start.
func (h *AssistedOnboardingHandler) StartAI(c *gin.Context) {
	var body aiStartBody
	if err := c.ShouldBindJSON(&body); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", "invalid JSON"), h.logger)
		return
	}
	if !h.ai.Enabled() {
		RespondErr(c, apperrors.NotFound("ai_setup"), h.logger)
		return
	}
	req, err := h.ai.Start(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"), c.GetString("user_id"), body.Consent, body.About)
	h.reply(c, req, err)
}

// SavePlan handles PUT .../assisted-onboarding/ai/plan: the seller's fixes and skips.
func (h *AssistedOnboardingHandler) SavePlan(c *gin.Context) {
	var plan onboard.Plan
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<20)
	if err := c.ShouldBindJSON(&plan); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", "invalid plan"), h.logger)
		return
	}
	if !h.ai.Enabled() {
		RespondErr(c, apperrors.NotFound("ai_setup"), h.logger)
		return
	}
	req, err := h.ai.SavePlan(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"), plan)
	h.reply(c, req, err)
}

// SavePages handles PUT .../assisted-onboarding/ai/pages: approve, skip, edit or replace page drafts.
func (h *AssistedOnboardingHandler) SavePages(c *gin.Context) {
	var body struct {
		Pages []assistedonboarding.PageDraftItem `json:"pages"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(&body); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", "invalid pages"), h.logger)
		return
	}
	if !h.ai.Enabled() {
		RespondErr(c, apperrors.NotFound("ai_setup"), h.logger)
		return
	}
	req, err := h.ai.SavePages(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"), body.Pages)
	h.reply(c, req, err)
}

// CreateAI handles POST .../assisted-onboarding/ai/create.
func (h *AssistedOnboardingHandler) CreateAI(c *gin.Context) {
	if !h.ai.Enabled() {
		RespondErr(c, apperrors.NotFound("ai_setup"), h.logger)
		return
	}
	req, err := h.ai.Create(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"))
	h.reply(c, req, err)
}

// AskPerson handles POST .../assisted-onboarding/ai/ask-person: hand the run to our team.
func (h *AssistedOnboardingHandler) AskPerson(c *gin.Context) {
	var body assistedSubmitBody
	if err := c.ShouldBindJSON(&body); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", "invalid JSON"), h.logger)
		return
	}
	req, err := h.svc.AskPerson(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId"), c.GetString("user_id"), body.Note, body.Consent)
	h.reply(c, req, err)
}

// StartOver handles POST .../assisted-onboarding/ai/start-over.
func (h *AssistedOnboardingHandler) StartOver(c *gin.Context) {
	if err := h.svc.StartOver(c.Request.Context(), c.GetString("tenant_id"), c.Param("storeId")); err != nil {
		RespondErr(c, err, h.logger)
		return
	}
	c.Status(http.StatusNoContent)
}
