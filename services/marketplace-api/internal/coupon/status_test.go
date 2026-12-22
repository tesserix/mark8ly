package coupon

import (
	"testing"
	"time"
)

func TestEffectiveStatus(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	for _, c := range []struct {
		status CouponStatus
		ends   *time.Time
		want   CouponStatus
	}{
		{CouponStatusActive, nil, CouponStatusActive},
		{CouponStatusActive, &future, CouponStatusActive},
		{CouponStatusActive, &past, CouponStatusExpired},
		{CouponStatusDisabled, &past, CouponStatusDisabled},
	} {
		cp := Coupon{Status: c.status, EndsAt: c.ends}
		if got := cp.EffectiveStatus(now); got != c.want {
			t.Errorf("status %s ends %v: got %s, want %s", c.status, c.ends, got, c.want)
		}
	}
}
