package admin

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/subscription"
)

// KeepStorePrices is what a "keep your store" Studio checkout would charge.
type KeepStorePrices struct {
	Currency     string `json:"currency"`
	MonthlyMinor int64  `json:"monthly_minor"`
	AnnualMinor  int64  `json:"annual_minor"`
}

// KeepStorePriceLookup returns the Studio monthly and annual amounts (minor
// units) for a tier and lower-case currency.
type KeepStorePriceLookup interface {
	StudioPrices(ctx context.Context, tier subscription.PriceTier, currency string) (monthly, annual int64, err error)
}

// WithKeepStorePrices attaches the Studio price lookup (cached 10 minutes).
// Without it keep_store_prices is omitted.
func (h *SubscriptionHandler) WithKeepStorePrices(l KeepStorePriceLookup) *SubscriptionHandler {
	h.keepPrices = newCachedPrices(l)
	return h
}

func (h *SubscriptionHandler) enrichKeepStorePrices(ctx context.Context, resp *SubscriptionResponse, s subscription.StoreSubscription) {
	if h.keepPrices == nil || s.BillingCurrency == nil {
		return
	}
	cur := strings.ToLower(strings.TrimSpace(*s.BillingCurrency))
	if cur == "" {
		return
	}
	m, a, err := h.keepPrices.StudioPrices(ctx, s.PriceTier, cur)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("keep-store prices unavailable; omitting from response", "err", err)
		}
		return
	}
	resp.KeepStorePrices = &KeepStorePrices{Currency: cur, MonthlyMinor: m, AnnualMinor: a}
}

// StripeKeepStorePrices reads the prices PriceIDFor resolves, so the page shows
// what checkout charges. No amount in the currency means an error, never a guess.
type StripeKeepStorePrices struct{ C *billingstripe.Client }

func (s StripeKeepStorePrices) StudioPrices(ctx context.Context, tier subscription.PriceTier, currency string) (int64, int64, error) {
	var out [2]int64
	for i, period := range []subscription.SubscriptionPeriod{subscription.PeriodMonthly, subscription.PeriodAnnual} {
		p, err := billingstripe.PriceFor(ctx, s.C, subscription.PlanStarter, period, currency, tier)
		if err != nil {
			return 0, 0, err
		}
		amt, ok := p.AmountIn(currency)
		if !ok {
			return 0, 0, fmt.Errorf("price %s has no %s amount", p.ID, currency)
		}
		out[i] = amt
	}
	return out[0], out[1], nil
}

const keepStorePricesTTL = 10 * time.Minute

type priceKey struct {
	tier     subscription.PriceTier
	currency string
}

type priceEntry struct {
	monthly, annual int64
	expires         time.Time
}

// cachedPrices memoises successful lookups by (tier, currency); errors are not cached.
type cachedPrices struct {
	next KeepStorePriceLookup
	now  func() time.Time
	mu   sync.Mutex
	m    map[priceKey]priceEntry
}

func newCachedPrices(next KeepStorePriceLookup) *cachedPrices {
	return &cachedPrices{next: next, now: time.Now, m: map[priceKey]priceEntry{}}
}

func (c *cachedPrices) StudioPrices(ctx context.Context, tier subscription.PriceTier, currency string) (int64, int64, error) {
	k := priceKey{tier, currency}
	c.mu.Lock()
	e, ok := c.m[k]
	c.mu.Unlock()
	if ok && c.now().Before(e.expires) {
		return e.monthly, e.annual, nil
	}
	m, a, err := c.next.StudioPrices(ctx, tier, currency)
	if err != nil {
		return 0, 0, err
	}
	c.mu.Lock()
	c.m[k] = priceEntry{m, a, c.now().Add(keepStorePricesTTL)}
	c.mu.Unlock()
	return m, a, nil
}
