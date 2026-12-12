// Package ratelimit provides shared quotas with bounded local development fallbacks.
package ratelimit

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

const maxBuckets = 10000

type entry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// PerIP limits requests using Gin's explicitly configured proxy trust policy.
func PerIP(rps float64, burst int) gin.HandlerFunc {
	return buildKeyedLimiter("ip:", rps, burst, extractIP)
}

// PerUser limits authenticated principals without retaining an unbounded user map.
func PerUser(requestsPerMinute, burst int) gin.HandlerFunc {
	return buildKeyedLimiter("user:", float64(requestsPerMinute)/60, burst, func(c *gin.Context) string { return c.GetString("user_id") })
}

func extractIP(c *gin.Context) string { return c.ClientIP() }

func buildKeyedLimiter(prefix string, rps float64, burst int, keyFn func(*gin.Context) string) gin.HandlerFunc {
	if rps <= 0 || math.IsNaN(rps) || math.IsInf(rps, 0) || burst < 1 {
		return func(c *gin.Context) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "unavailable", "message": "service temporarily unavailable"})
		}
	}
	var mu sync.Mutex
	buckets := make(map[string]*entry)
	ttl := max(2*time.Minute, time.Duration(float64(2*time.Second)*float64(burst)/rps))
	nextSweep := time.Now().Add(ttl)
	retryAfter := strconv.FormatInt(int64(max(1, math.Ceil(1/rps))), 10)
	return func(c *gin.Context) {
		identity := keyFn(c)
		if identity == "" {
			c.Next()
			return
		}
		if limiter := shared.Load(); limiter != nil {
			scope := prefix
			if prefix == "ip:" {
				scope += c.Request.Method + ":" + c.FullPath()
			}
			allowed, wait, err := limiter.Token(c.Request.Context(), scope, identity, rps, burst)
			if err != nil {
				c.Header("Retry-After", "1")
				c.AbortWithStatusJSON(503, gin.H{"error": "unavailable", "message": "service temporarily unavailable"})
				return
			}
			if !allowed {
				c.Header("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
				c.AbortWithStatusJSON(429, gin.H{"error": "rate_limited", "message": "too many requests, please try again later"})
				return
			}
			c.Next()
			return
		}
		key := prefix + identity
		now := time.Now()
		mu.Lock()
		if !now.Before(nextSweep) {
			for k, e := range buckets {
				if now.Sub(e.lastSeen) >= ttl {
					delete(buckets, k)
				}
			}
			nextSweep = now.Add(min(ttl, time.Minute))
		}
		e := buckets[key]
		if e == nil && len(buckets) < maxBuckets {
			e = &entry{limiter: rate.NewLimiter(rate.Limit(rps), burst)}
			buckets[key] = e
		}
		allowed := false
		if e != nil {
			e.lastSeen = now
			allowed = e.limiter.AllowN(now, 1)
		}
		mu.Unlock()
		if !allowed {
			c.Header("Retry-After", retryAfter)
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "rate_limited", "message": "too many requests, please try again later"})
			return
		}
		c.Next()
	}
}
