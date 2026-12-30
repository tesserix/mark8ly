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

// assistedPerTenant keys an assisted-onboarding limiter on the tenant so one store cannot flood storage or the support queue.
func assistedPerTenant(prefix string, perHour float64, burst int) gin.HandlerFunc {
	return buildKeyedLimiter(prefix, perHour/3600.0, burst, func(c *gin.Context) string {
		return strings.ToLower(strings.TrimSpace(c.GetString("tenant_id")))
	})
}

// AssistedUploadPerTenant bounds upload prepare and complete (two calls a file): a 400 burst, 4000 an hour covers the file cap plus retries.
func AssistedUploadPerTenant() gin.HandlerFunc {
	return assistedPerTenant("assisted:upload:tenant:", 4000, 400)
}

// AssistedMutatePerTenant bounds file removals: a 50 burst, 600 an hour.
func AssistedMutatePerTenant() gin.HandlerFunc {
	return assistedPerTenant("assisted:mutate:tenant:", 600, 50)
}

// AssistedCreatePerTenant bounds AI Create, on its own budget so reading files cannot use it up: a 5 burst, 20 an hour.
func AssistedCreatePerTenant() gin.HandlerFunc {
	return assistedPerTenant("assisted:create:tenant:", 20, 5)
}

// AssistedSubmitPerTenant bounds submits: a 3 burst, 6 an hour.
func AssistedSubmitPerTenant() gin.HandlerFunc {
	return assistedPerTenant("assisted:submit:tenant:", 6, 3)
}
