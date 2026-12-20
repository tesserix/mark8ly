// Package gate derives how close a store is to losing the ability to trade
// because its free period is ending. It is the single owner of the phase
// thresholds; the admin API, the storefront order gate and the reminder
// ladder all read it so they cannot disagree about the same store.
package gate

import (
	"math"
	"time"

	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/statemachine"
)

// Phase is the escalation level shown to the merchant.
type Phase string

const (
	PhaseOK       Phase = "ok"
	PhaseNotice   Phase = "notice"
	PhaseWarning  Phase = "warning"
	PhaseUrgent   Phase = "urgent"
	PhaseReadOnly Phase = "read_only"
)

// Days before the free period ends at which each phase begins.
const (
	NoticeDays  = 14
	WarningDays = 7
	UrgentDays  = 3
)

// Gate is the computed billing posture of one store at one instant.
type Gate struct {
	Phase         Phase      `json:"phase"`
	DaysLeft      int        `json:"days_left"`
	EndsAt        *time.Time `json:"ends_at,omitempty"`
	AcceptsOrders bool       `json:"accepts_orders"`
}

// Compute returns the gate for a subscription. endsAt is the effective end of
// the free period (trial.EndsAt); it only matters before billing starts.
func Compute(status subscription.SubscriptionStatus, endsAt time.Time, hasPaymentMethod bool, now time.Time) Gate {
	if statemachine.IsReadOnly(status) {
		return Gate{Phase: PhaseReadOnly}
	}
	if !preBilling(status) {
		return Gate{Phase: PhaseOK, AcceptsOrders: true}
	}
	end := endsAt.UTC()
	days := daysLeft(end, now)
	g := Gate{Phase: PhaseOK, DaysLeft: days, EndsAt: &end, AcceptsOrders: true}
	if !hasPaymentMethod {
		g.Phase = phaseFor(days)
	}
	return g
}

func preBilling(s subscription.SubscriptionStatus) bool {
	return s == subscription.StatusTrialing || s == subscription.StatusSignup
}

// daysLeft rounds a partial day up so "0 days" never shows while time remains.
func daysLeft(end, now time.Time) int {
	d := int(math.Ceil(end.Sub(now).Hours() / 24))
	if d < 0 {
		return 0
	}
	return d
}

func phaseFor(days int) Phase {
	switch {
	case days <= UrgentDays:
		return PhaseUrgent
	case days <= WarningDays:
		return PhaseWarning
	case days <= NoticeDays:
		return PhaseNotice
	default:
		return PhaseOK
	}
}
