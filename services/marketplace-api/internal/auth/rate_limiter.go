package auth

import (
	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/ratelimit"
)

// NewPerUserRateLimiter enforces a bounded process-local token bucket per authenticated user.
func NewPerUserRateLimiter(requestsPerMinute, burst int) gin.HandlerFunc {
	return ratelimit.PerUser(requestsPerMinute, burst)
}
