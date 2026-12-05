package session

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/session/internalauth"
)

// RequireInternalAuthForUserHeader guards the /api/v1 sessions and MFA
// routes, which take the user from X-User-Id (set by marketplace-api's
// account proxy). On a public engine that header is a claim anyone can
// make, so a request carrying it must also carry the internal secret.
// Requests without it go on to the session cookie. An empty secret trusts
// the header, as the rest of marketplace-api's internal auth does in dev;
// config refuses an empty secret everywhere else.
func RequireInternalAuthForUserHeader(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("X-User-Id") != "" && secret != "" &&
			!internalauth.Equal(c.GetHeader(internalauth.Header), secret) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error":   "unauthorized",
				"message": "internal auth required",
			})
			return
		}
		c.Next()
	}
}
