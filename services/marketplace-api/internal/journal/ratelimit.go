package journal

import (
	"time"

	"github.com/mark8ly/marketplace-api/internal/ratelimit"
)

// SubscribeRateWindow is the sliding-window length used for per-IP
// counting on the public journal subscribe endpoint.
const SubscribeRateWindow = 10 * time.Minute

// SubscribeRateMax is the number of requests a single IP may make inside
// SubscribeRateWindow before Allow starts returning false.
const SubscribeRateMax = 5

// RateLimiter is bounded process-local abuse protection for public subscriptions.
// A shared edge or datastore is required for an estate-wide quota.
type RateLimiter struct{ window *ratelimit.Window }

func NewRateLimiter() *RateLimiter {
	return &RateLimiter{window: ratelimit.NewWindow(SubscribeRateWindow, SubscribeRateMax)}
}

func (r *RateLimiter) Allow(ip string) bool { return r.window.Allow(ip) }
