package journal

import (
	"context"
	"time"

	"github.com/mark8ly/marketplace-api/internal/ratelimit"
)

// SubscribeRateWindow is the sliding-window length used for per-IP
// counting on the public journal subscribe endpoint.
const SubscribeRateWindow = 10 * time.Minute

// SubscribeRateMax is the number of requests a single IP may make inside
// SubscribeRateWindow before Allow starts returning false.
const SubscribeRateMax = 5

// RateLimiter enforces a shared sliding window for public subscriptions.
type RateLimiter struct{ window *ratelimit.Window }

func NewRateLimiter() *RateLimiter {
	return &RateLimiter{window: ratelimit.NewWindow(SubscribeRateWindow, SubscribeRateMax, "journal-subscription")}
}

func (r *RateLimiter) Allow(ip string) bool { return r.window.Allow(ip) }

func (r *RateLimiter) AllowContext(ctx context.Context, ip string) bool {
	return r.window.AllowContext(ctx, ip)
}
