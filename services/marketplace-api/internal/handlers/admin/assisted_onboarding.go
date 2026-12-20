package admin

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// AssistedOnboardingHandler serves the merchant half of assisted onboarding.
type AssistedOnboardingHandler struct {
	svc    *assistedonboarding.Service
	logger *slog.Logger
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
	ID          string     `json:"id,omitempty"`
	Status      string     `json:"status"`
	Note        string     `json:"note"`
	RequestedAt *time.Time `json:"requested_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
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
		ID: req.ID, Status: req.Status, Note: req.MerchantNote, RequestedAt: req.RequestedAt, CompletedAt: req.CompletedAt,
		FilesArchived: req.ArchivedAt != nil, FilesDeleted: req.PurgedAt != nil, Files: []assistedFileResponse{},
		ReviewRequestedAt: req.ReviewRequestedAt, AutoApproveAt: req.AutoApproveAt(),
		ChangeRequests: append([]assistedonboarding.ChangeRequest{}, req.ChangeRequests...), ChangeRoundsUsed: len(req.ChangeRequests),
		ChangeRoundsAllowed: assistedonboarding.MaxChangeRounds,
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
	if v.Request == nil || v.Request.TenantID != c.GetString("tenant_id") {
		c.JSON(http.StatusOK, gin.H{"data": assistedRequestResponse{Status: "none", Files: []assistedFileResponse{},
			ChangeRequests: []assistedonboarding.ChangeRequest{}, ChangeRoundsAllowed: assistedonboarding.MaxChangeRounds}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toAssistedRequest(v.Request, v.Files)})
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
