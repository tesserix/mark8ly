package subscription

import "testing"

// Merchant-facing names match the admin's PlanBadge: the public plan (id
// starter) is sold as "Studio"; the hand-set tiers above it are renamed.
func TestPlanDisplayName(t *testing.T) {
	for plan, want := range map[SubscriptionPlan]string{
		PlanTrial: "Trial", PlanStarter: "Studio", PlanStudio: "Studio Plus", PlanPro: "Studio Pro",
	} {
		if got := PlanDisplayName(plan); got != want {
			t.Errorf("PlanDisplayName(%q) = %q, want %q", plan, got, want)
		}
	}
}
