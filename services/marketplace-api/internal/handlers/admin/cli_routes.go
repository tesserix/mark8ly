package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/authz"
)

// RegisterCLIContext exposes verified identity without accepting caller identity headers.
func RegisterCLIContext(router *gin.RouterGroup, verifier auth.TokenVerifier, permissions *authz.Middleware) {
	if verifier == nil || permissions == nil {
		return
	}
	group := router.Group("/cli", auth.GIPBearerAuth(verifier), auth.RequireTenantClaim(),
		auth.NewPerUserRateLimiter(60, 10), permissions.RequireTenantRelation(authz.RoleStaff))
	group.GET("/context", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"data": gin.H{
			"user_id":     c.GetString("user_id"),
			"tenant_id":   c.GetString("tenant_id"),
			"auth_method": "gip_bearer",
		}})
	})
}
