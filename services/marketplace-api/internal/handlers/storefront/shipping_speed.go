package storefront

import (
	"strings"

	"github.com/shopspring/decimal"
)

// Shoppers choose a speed, not a courier: carrier quotes are reduced to one
// option per speed (the cheapest), the way most stores present delivery.
// Checkout re-quotes the carrier for the chosen service, so this only
// narrows what is shown.

var speedTiers = []struct{ key, label string }{
	{"standard", "Standard"},
	{"express", "Express"},
	{"overnight", "Overnight"},
}

// serviceText is the service half of "Carrier · Service", lower-cased; the
// carrier name ("Allied Express Overnight") must not decide the speed.
func serviceText(r shippingRateResponse) string {
	t := r.ServiceName
	if i := strings.LastIndex(t, " · "); i >= 0 {
		t = t[i+len(" · "):]
	}
	return strings.ToLower(strings.ReplaceAll(t, "_", " "))
}

func speedOf(r shippingRateResponse) string {
	t := serviceText(r)
	switch {
	case strings.Contains(t, "overnight") || strings.Contains(t, "next day") || strings.Contains(t, "same day"):
		return "overnight"
	case strings.Contains(t, "express") || strings.Contains(t, "priority"):
		return "express"
	}
	return "standard"
}

// addOn marks delivery variants of a base service ("leave at door",
// "signature required") that would otherwise crowd the list.
func addOn(r shippingRateResponse) bool {
	t := serviceText(r)
	return strings.Contains(t, "leave at door") || strings.Contains(t, "signature") || strings.Contains(t, "authority to leave")
}

func groupBySpeed(rates []shippingRateResponse) []shippingRateResponse {
	if len(rates) == 0 {
		return rates
	}
	plain := make([]shippingRateResponse, 0, len(rates))
	for _, r := range rates {
		if !addOn(r) {
			plain = append(plain, r)
		}
	}
	if len(plain) == 0 {
		plain = rates
	}
	best := map[string]shippingRateResponse{}
	for _, r := range plain {
		k := speedOf(r)
		cur, ok := best[k]
		if !ok || cheaper(r, cur) {
			best[k] = r
		}
	}
	out := make([]shippingRateResponse, 0, len(speedTiers))
	for _, t := range speedTiers {
		if r, ok := best[t.key]; ok {
			r.Tier, r.Name = t.key, t.label
			out = append(out, r)
		}
	}
	return out
}

func cheaper(a, b shippingRateResponse) bool {
	pa, errA := decimal.NewFromString(a.Price)
	pb, errB := decimal.NewFromString(b.Price)
	if errA != nil || errB != nil {
		return false
	}
	if !pa.Equal(pb) {
		return pa.LessThan(pb)
	}
	return a.EstimatedDays > 0 && (b.EstimatedDays == 0 || a.EstimatedDays < b.EstimatedDays)
}
