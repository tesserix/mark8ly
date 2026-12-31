package invitation

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
)

// Handler is the HTTP layer for invitation endpoints.
type Handler struct {
	svc *Service
}

// NewHandler constructs a Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register mounts invitation routes onto the given gin.RouterGroups.
//
// Public routes (unauthenticated callers, e.g. the accept page):
//   - GET  /api/v1/invitations/verify?token=…
//   - POST /api/v1/invitations/accept
//
// Internal routes (trusted in-cluster callers, i.e. admin BFF):
//   - POST   /internal/tenants/:id/invitations
//   - GET    /internal/tenants/:id/invitations
//   - DELETE /internal/tenants/:id/invitations/:inv_id
//   - GET    /internal/tenants/:id/members
//   - POST   /internal/tenants/:id/members/remove
func (h *Handler) Register(public *gin.RouterGroup, internal *gin.RouterGroup) {
	pub := public.Group("/invitations")
	{
		pub.GET("/verify", h.verify)
		pub.POST("/accept", h.accept)
	}

	inv := internal.Group("/tenants/:id/invitations")
	{
		inv.POST("", h.create)
		inv.GET("", h.listPending)
		inv.DELETE("/:inv_id", h.revoke)
	}
	internal.GET("/tenants/:id/members", h.listMembers)
	internal.PATCH("/tenants/:id/members/role", h.updateMemberRole)
	internal.POST("/tenants/:id/members/remove", h.removeMember)

	// Ownership transfer (#1699). uid is the signed-in caller, set by the
	// admin BFF from its session; the service checks who may do what.
	tr := internal.Group("/tenants/:id/ownership-transfer")
	{
		tr.GET("", h.getTransfer)
		tr.POST("", h.startTransfer)
		tr.DELETE("", h.cancelTransfer)
		tr.POST("/confirm", h.confirmTransfer)
		tr.GET("/verify", h.verifyTransfer)
		tr.POST("/accept", h.acceptTransfer)
	}

	// Co-owners (#1565): start emails the acting owner a code; confirm applies.
	internal.POST("/tenants/:id/coowners", h.startOwnerChange)
	internal.POST("/tenants/:id/coowners/confirm", h.confirmOwnerChange)
}

type ownerChangeRequest struct {
	UID    string `json:"uid"`
	Email  string `json:"email"`
	Action string `json:"action"`
	Code   string `json:"code"`
}

func (h *Handler) startOwnerChange(c *gin.Context) {
	var req ownerChangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_body", "message": "request body is not valid JSON"})
		return
	}
	if err := h.svc.StartOwnerChange(c.Request.Context(), c.Param("id"), req.UID, req.Action, req.Email); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"data": gin.H{"sent": true}})
}

func (h *Handler) confirmOwnerChange(c *gin.Context) {
	var req ownerChangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_body", "message": "request body is not valid JSON"})
		return
	}
	oc, err := h.svc.ConfirmOwnerChange(c.Request.Context(), c.Param("id"), req.UID, req.Code)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"action": oc.Action, "email": oc.TargetEmail}})
}

type transferRequest struct {
	UID     string `json:"uid"`
	ToEmail string `json:"to_email"`
	Code    string `json:"code"`
	Token   string `json:"token"`
}

func bindTransfer(c *gin.Context) (transferRequest, bool) {
	var req transferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_body", "message": "request body is not valid JSON"})
		return req, false
	}
	return req, true
}

func (h *Handler) getTransfer(c *gin.Context) {
	tr, err := h.svc.GetTransfer(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": tr})
}

func (h *Handler) startTransfer(c *gin.Context) {
	req, ok := bindTransfer(c)
	if !ok {
		return
	}
	tr, err := h.svc.StartTransfer(c.Request.Context(), c.Param("id"), req.UID, req.ToEmail)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": tr})
}

func (h *Handler) confirmTransfer(c *gin.Context) {
	req, ok := bindTransfer(c)
	if !ok {
		return
	}
	tr, err := h.svc.ConfirmTransfer(c.Request.Context(), c.Param("id"), req.UID, req.Code)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": tr})
}

func (h *Handler) cancelTransfer(c *gin.Context) {
	req, ok := bindTransfer(c)
	if !ok {
		return
	}
	if err := h.svc.CancelTransfer(c.Request.Context(), c.Param("id"), req.UID); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"cancelled": true}})
}

func (h *Handler) verifyTransfer(c *gin.Context) {
	v, err := h.svc.VerifyTransfer(c.Request.Context(), c.Param("id"), c.Query("token"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": v})
}

func (h *Handler) acceptTransfer(c *gin.Context) {
	req, ok := bindTransfer(c)
	if !ok {
		return
	}
	if err := h.svc.AcceptTransfer(c.Request.Context(), c.Param("id"), req.Token, req.UID); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"accepted": true}})
}

func (h *Handler) listMembers(c *gin.Context) {
	rows, err := h.svc.ListMembers(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows})
}

type updateMemberRoleRequest struct {
	Email   string `json:"email"`
	NewRole string `json:"new_role"`
	UID     string `json:"uid"`
}

func (h *Handler) updateMemberRole(c *gin.Context) {
	var req updateMemberRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_body",
			"message": "request body is not valid JSON",
		})
		return
	}
	result, err := h.svc.UpdateMemberRole(c.Request.Context(), UpdateMemberRoleInput{
		TenantID:    c.Param("id"),
		TargetEmail: req.Email,
		NewRole:     req.NewRole,
		ActorUID:    req.UID,
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}

type removeMemberRequest struct {
	Email string `json:"email"`
	UID   string `json:"uid"`
}

// removeMember takes a teammate off the store. uid is the signed-in
// caller; the service checks who may remove whom.
func (h *Handler) removeMember(c *gin.Context) {
	var req removeMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_body",
			"message": "request body is not valid JSON",
		})
		return
	}
	if err := h.svc.RemoveMember(c.Request.Context(), RemoveMemberInput{
		TenantID:    c.Param("id"),
		TargetEmail: req.Email,
		ActorUID:    req.UID,
	}); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type createRequest struct {
	Email   string `json:"email"`
	Role    string `json:"role"`
	UID     string `json:"uid"`
	StoreID string `json:"store_id,omitempty"`
}

func (h *Handler) create(c *gin.Context) {
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_body",
			"message": "request body is not valid JSON",
		})
		return
	}
	inv, err := h.svc.Create(c.Request.Context(), CreateInput{
		TenantID:        c.Param("id"),
		StoreID:         req.StoreID,
		Email:           req.Email,
		Role:            req.Role,
		InvitedByUserID: req.UID,
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": inv})
}

func (h *Handler) listPending(c *gin.Context) {
	rows, err := h.svc.ListPending(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows})
}

type revokeRequest struct {
	UID string `json:"uid"`
}

func (h *Handler) revoke(c *gin.Context) {
	var req revokeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_body",
			"message": "request body is not valid JSON",
		})
		return
	}
	if err := h.svc.Revoke(c.Request.Context(), c.Param("id"), c.Param("inv_id"), req.UID); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"revoked": true}})
}

func (h *Handler) verify(c *gin.Context) {
	res, err := h.svc.Verify(c.Request.Context(), c.Query("token"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": res})
}

type acceptRequest struct {
	Token         string `json:"token"`
	UID           string `json:"uid"`
	VerifiedEmail string `json:"verified_email"`
	// Zitadel path only — the password to create the invitee's account
	// with, and the name to put on its profile. All three are ignored
	// under GIP, where the account exists before this call. See
	// AcceptInput's doc.
	Password  string `json:"password,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
}

func (h *Handler) accept(c *gin.Context) {
	var req acceptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_body",
			"message": "request body is not valid JSON",
		})
		return
	}
	res, err := h.svc.Accept(c.Request.Context(), AcceptInput{
		Token:         req.Token,
		UID:           req.UID,
		VerifiedEmail: req.VerifiedEmail,
		Password:      req.Password,
		FirstName:     req.FirstName,
		LastName:      req.LastName,
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": res})
}

func respondError(c *gin.Context, err error) {
	if ae, ok := apperrors.As(err); ok {
		c.JSON(ae.Status, gin.H{"error": ae.Code, "message": ae.Message})
		return
	}
	slog.ErrorContext(c.Request.Context(), "invitation: unexpected error", "path", c.FullPath(), "err", err)
	c.JSON(http.StatusInternalServerError, gin.H{
		"error":   "internal_error",
		"message": "an unexpected error occurred",
	})
}
