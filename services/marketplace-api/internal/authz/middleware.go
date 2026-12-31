package authz

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// Middleware bundles a Client and a logger so each route's
// RequireTenantRelation call doesn't need to thread them through.
type Middleware struct {
	client Client
	logger *slog.Logger
	// primary returns the tenant's owner_user_id and owner_email; nil fails
	// every RolePrimaryOwner check closed.
	primary func(ctx context.Context, tenantID string) (uid, email string, err error)
}

// RolePrimaryOwner is not a stored relation: it means the owner role plus
// being the tenant's primary owner (tenants.owner_user_id). Co-owners hold
// the owner role but not this (#1565).
const RolePrimaryOwner Role = "primary_owner"

// SetPrimaryOwner wires the lookup RolePrimaryOwner checks use.
func (m *Middleware) SetPrimaryOwner(fn func(ctx context.Context, tenantID string) (uid, email string, err error)) {
	m.primary = fn
}

// NewMiddleware constructs a Middleware. logger may be nil.
func NewMiddleware(c Client, logger *slog.Logger) *Middleware {
	return &Middleware{client: c, logger: logger}
}

// RequireTenantRelation returns a gin.HandlerFunc that aborts with 404
// unless the caller (identified by user_id in the gin context) holds the
// given role on the tenant (identified by tenant_id in the gin context).
//
// Per spec §13.1.1 the response on deny is 404 not_found, not 403, to
// prevent existence leaks across tenants.
//
// The middleware depends on upstream middleware (auth + tenant) having
// populated the user_id and tenant_id keys on the gin context. M5 wires
// that upstream chain. For tests, set the keys directly via c.Set.
func (m *Middleware) RequireTenantRelation(role Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetString("user_id")
		tenantID := c.GetString("tenant_id")
		if userID == "" || tenantID == "" {
			respondNotFound(c)
			return
		}
		check := role
		if role == RolePrimaryOwner {
			check = RoleOwner
		}
		ok, err := m.client.Check(c.Request.Context(), userID, string(check), tenantID)
		if err != nil {
			if m.logger != nil {
				m.logger.Error("authz check failed",
					"user_id", userID, "tenant_id", tenantID, "role", role, "err", err)
			}
			respondInternal(c)
			return
		}
		if !ok {
			respondNotFound(c)
			return
		}
		if role == RolePrimaryOwner {
			if m.primary == nil {
				respondNotFound(c)
				return
			}
			uid, email, err := m.primary(c.Request.Context(), tenantID)
			if err != nil {
				if m.logger != nil {
					m.logger.Error("authz primary owner lookup failed", "tenant_id", tenantID, "err", err)
				}
				respondInternal(c)
				return
			}
			callerEmail := c.GetString("user_email")
			if userID != uid && (callerEmail == "" || !strings.EqualFold(callerEmail, email)) {
				respondNotFound(c)
				return
			}
		}
		c.Next()
	}
}

func respondNotFound(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusNotFound, map[string]any{
		"error":   string(apperrors.CodeNotFound),
		"message": "not found",
	})
}

func respondInternal(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusInternalServerError, map[string]any{
		"error":   "internal",
		"message": "internal server error",
	})
}
