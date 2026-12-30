package internalsvc

import (
	"context"
	"net/http"
	"net/mail"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// billingEmailFn is subscription.UpdateTenantBillingEmail bound to the
// service's db and Stripe client by main.go.
type billingEmailFn func(ctx context.Context, tenantID, email string) error

// BillingEmailHandler answers PATCH /internal/tenants/:tenantID/billing-email,
// called by platform-api when store ownership moves (#1699).
type BillingEmailHandler struct{ update billingEmailFn }

// NewBillingEmailHandler constructs a BillingEmailHandler.
func NewBillingEmailHandler(update billingEmailFn) *BillingEmailHandler {
	return &BillingEmailHandler{update: update}
}

type billingEmailRequest struct {
	Email string `json:"email"`
}

// Update handles the PATCH. A failure is 500 so the caller's outbox retries.
func (h *BillingEmailHandler) Update(c *gin.Context) {
	tenantID := c.Param("tenantID")
	if _, err := uuid.Parse(tenantID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_tenant_id", "message": "tenant id must be a UUID"})
		return
	}
	var req billingEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "validation_failed", "message": err.Error()})
		return
	}
	email := strings.TrimSpace(req.Email)
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_email", "message": "a valid email is required"})
		return
	}
	if err := h.update(c.Request.Context(), tenantID, email); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "update_failed", "message": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// Register mounts the endpoint behind the shared X-Internal-Auth secret.
func (h *BillingEmailHandler) Register(group *gin.RouterGroup, internalSecret string) {
	group.PATCH("/tenants/:tenantID/billing-email", RequireInternalAuth(internalSecret), h.Update)
}
