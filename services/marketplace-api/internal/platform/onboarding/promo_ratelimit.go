package onboarding

import (
	"context"
	"time"

	"github.com/mark8ly/marketplace-api/internal/ratelimit"
)

// PromoRateWindow and PromoRateMax bound how often one client may test promo
// codes. A code checker is a guessing surface by nature, and this route is
// unauthenticated like the rest of the onboarding wizard (mark8ly#620).
//
// Set deliberately loose. A merchant retyping a code they hold gets several
// attempts; someone enumerating a namespace gets nowhere near enough. The
// codes themselves are the real defence — the console mints human campaign
// codes, and the per-email cap means a guessed code is still only redeemable
// once per address.
const (
	PromoRateWindow = 10 * time.Minute
	PromoRateMax    = 20
)

// PromoRateLimiter enforces a shared backend sliding window. The onboarding
// server action separately limits the visitor identity available at that boundary.
type PromoRateLimiter struct{ window *ratelimit.Window }

func NewPromoRateLimiter() *PromoRateLimiter {
	return &PromoRateLimiter{window: ratelimit.NewWindow(PromoRateWindow, PromoRateMax, "onboarding-promo")}
}

func (r *PromoRateLimiter) Allow(ip string) bool { return r.window.Allow(ip) }

func (r *PromoRateLimiter) AllowContext(ctx context.Context, ip string) bool {
	return r.window.AllowContext(ctx, ip)
}
