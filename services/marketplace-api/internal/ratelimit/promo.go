package ratelimit

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// PromoPerIP limits promo attempts to a five-request burst and five/hour refill.
func PromoPerIP() gin.HandlerFunc {
	// 5/hour = 5/(3600s) ≈ 0.00139 rps, burst=5
	const rps = 5.0 / 3600.0
	const burst = 5
	return buildKeyedLimiter("promo:ip:", rps, burst, func(c *gin.Context) string {
		return extractIP(c)
	})
}

// PromoPerTenant limits each authenticated tenant to a ten-request burst and ten/day refill.
func PromoPerTenant() gin.HandlerFunc {
	// 10/24h = 10/86400s ≈ 0.0001157 rps, burst=10
	const rps = 10.0 / 86400.0
	const burst = 10
	return buildKeyedLimiter("promo:tenant:", rps, burst, func(c *gin.Context) string {
		return strings.ToLower(strings.TrimSpace(c.GetString("tenant_id")))
	})
}
