package gate_test

import (
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/billing/gate"
	"github.com/mark8ly/marketplace-api/internal/subscription"
)

var now = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

func in(days float64) time.Time { return now.Add(time.Duration(days * 24 * float64(time.Hour))) }

func TestCompute_Phase(t *testing.T) {
	cases := []struct {
		name   string
		status subscription.SubscriptionStatus
		endsAt time.Time
		hasPM  bool
		phase  gate.Phase
		days   int
		orders bool
	}{
		{"trial far from end", subscription.StatusTrialing, in(40), false, gate.PhaseOK, 40, true},
		{"just outside notice window", subscription.StatusTrialing, in(14.5), false, gate.PhaseOK, 15, true},
		{"exactly 14 days is notice", subscription.StatusTrialing, in(14), false, gate.PhaseNotice, 14, true},
		{"8 days is notice", subscription.StatusTrialing, in(8), false, gate.PhaseNotice, 8, true},
		{"7 days is warning", subscription.StatusTrialing, in(7), false, gate.PhaseWarning, 7, true},
		{"4 days is warning", subscription.StatusTrialing, in(4), false, gate.PhaseWarning, 4, true},
		{"3 days is urgent", subscription.StatusTrialing, in(3), false, gate.PhaseUrgent, 3, true},
		{"final partial day rounds up to 1", subscription.StatusTrialing, in(0.3), false, gate.PhaseUrgent, 1, true},
		{"card on file stays ok near the end", subscription.StatusTrialing, in(2), true, gate.PhaseOK, 2, true},
		{"signup without plan follows the same clock", subscription.StatusSignup, in(5), false, gate.PhaseWarning, 5, true},
		{"expired is read only", subscription.StatusExpired, in(-1), false, gate.PhaseReadOnly, 0, false},
		{"store closed is read only", subscription.StatusStoreClosed, in(-200), false, gate.PhaseReadOnly, 0, false},
		{"pending delete is read only", subscription.StatusPendingHardDelete, in(-400), false, gate.PhaseReadOnly, 0, false},
		{"active is ok", subscription.StatusActive, in(-5), true, gate.PhaseOK, 0, true},
		{"past due keeps selling", subscription.StatusPastDue, in(-5), true, gate.PhaseOK, 0, true},
		{"trial past its end but not yet expired by cron is urgent", subscription.StatusTrialing, in(-0.2), false, gate.PhaseUrgent, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := gate.Compute(tc.status, tc.endsAt, tc.hasPM, now)
			if g.Phase != tc.phase {
				t.Errorf("phase = %s, want %s", g.Phase, tc.phase)
			}
			if g.DaysLeft != tc.days {
				t.Errorf("days_left = %d, want %d", g.DaysLeft, tc.days)
			}
			if g.AcceptsOrders != tc.orders {
				t.Errorf("accepts_orders = %v, want %v", g.AcceptsOrders, tc.orders)
			}
		})
	}
}

func TestCompute_EndsAtOnlyForPreBillingStates(t *testing.T) {
	if g := gate.Compute(subscription.StatusActive, in(5), true, now); g.EndsAt != nil {
		t.Errorf("active must not expose a trial end, got %v", g.EndsAt)
	}
	if g := gate.Compute(subscription.StatusTrialing, in(5), false, now); g.EndsAt == nil || !g.EndsAt.Equal(in(5)) {
		t.Errorf("trialing must expose the trial end, got %v", g.EndsAt)
	}
}
