package apikeys

import (
	"github.com/mark8ly/marketplace-api/internal/ratelimit"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/mark8ly/marketplace-api/internal/metrics"
)

// RateLimiter enforces shared API-key quotas, with a bounded local development fallback.
type RateLimiter struct {
	mu         sync.Mutex
	buckets    map[string]*entry
	evictAfter time.Duration
	now        func() time.Time
	stop       chan struct{}
	stopOnce   sync.Once
}

type entry struct {
	limiter    *rate.Limiter
	lastSeenAt time.Time
}

// NewRateLimiter constructs an in-memory limiter and starts the janitor.
// Call Stop on shutdown.
func NewRateLimiter() *RateLimiter {
	l := &RateLimiter{
		buckets:    make(map[string]*entry),
		evictAfter: 10 * time.Minute,
		now:        time.Now,
		stop:       make(chan struct{}),
	}
	go l.janitor()
	return l
}

// Stop halts the janitor goroutine. Idempotent.
func (l *RateLimiter) Stop() {
	l.stopOnce.Do(func() { close(l.stop) })
}

// Allow consumes one token from the (key, perMinute) bucket. Returns true
// when the request may proceed.
func (l *RateLimiter) Allow(key string, perMinute int) bool {
	if perMinute <= 0 {
		perMinute = 100
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	e, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= 10000 {
			for k, bucket := range l.buckets {
				if now.Sub(bucket.lastSeenAt) >= l.evictAfter {
					delete(l.buckets, k)
				}
			}
			if len(l.buckets) >= 10000 {
				return false
			}
		}
		// rate.Limit is per-second; perMinute requests per minute = perMinute/60 per second.
		// Burst = full minute's worth so steady-state usage doesn't trip on the first request.
		e = &entry{
			limiter: rate.NewLimiter(rate.Limit(float64(perMinute)/60.0), perMinute),
		}
		l.buckets[key] = e
	}
	e.lastSeenAt = now
	e.limiter.SetLimitAt(now, rate.Limit(float64(perMinute)/60))
	e.limiter.SetBurstAt(now, perMinute)
	return e.limiter.AllowN(now, 1)
}

// Middleware is the Gin handler that enforces the per-key bucket. Reads
// `api_key_id` + `api_key_rate_limit` from the context (populated by the
// auth middleware). Responds 429 on bucket exhaustion.
func (l *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		keyID := c.GetString("api_key_id")
		if keyID == "" {
			c.Next()
			return
		}
		perMin, _ := c.Get("api_key_rate_limit")
		limit, _ := perMin.(int)
		effective := limit
		if effective <= 0 {
			effective = 100
		}
		allowed, wait, quotaErr := ratelimit.SharedToken(c.Request.Context(), "api-key", keyID, float64(effective)/60, effective)
		if quotaErr != nil {
			c.Header("Retry-After", "1")
			c.AbortWithStatusJSON(503, gin.H{"error": "unavailable", "message": "service temporarily unavailable"})
			return
		}
		if wait < 0 {
			allowed = l.Allow(keyID, limit)
		}
		if !allowed {
			metrics.APIKeyRateLimitedTotal.WithLabelValues(rateTier(limit)).Inc()
			effectiveLimit := limit
			if effectiveLimit <= 0 {
				effectiveLimit = 100
			}
			retry := math.Max(1, math.Ceil(60/float64(effectiveLimit)))
			if wait > 0 {
				retry = math.Max(1, math.Ceil(wait.Seconds()))
			}
			c.Header("Retry-After", strconv.Itoa(int(retry)))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error":   "rate_limit_exceeded",
				"message": "API key rate limit exceeded",
			})
			return
		}
		c.Next()
	}
}

// rateTier classifies a per-minute limit into a low-cardinality label so
// metric series stay bounded.
func rateTier(perMinute int) string {
	switch {
	case perMinute <= 0:
		return "default"
	case perMinute <= 100:
		return "tier_100"
	case perMinute <= 200:
		return "tier_200"
	case perMinute <= 500:
		return "tier_500"
	default:
		return "tier_1000_plus"
	}
}

func (l *RateLimiter) janitor() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			l.evictStale()
		case <-l.stop:
			return
		}
	}
}

func (l *RateLimiter) evictStale() {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := l.now().Add(-l.evictAfter)
	for k, e := range l.buckets {
		if e.lastSeenAt.Before(cutoff) {
			delete(l.buckets, k)
		}
	}
}

// Size returns the current bucket count. Test-only.
func (l *RateLimiter) Size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}
