package stripe

import (
	"context"
	"strings"

	sdk "github.com/stripe/stripe-go/v82"
)

// Price represents a Stripe Price object.
type Price struct {
	ID          string            `json:"id"`
	Object      string            `json:"object"`
	Currency    string            `json:"currency"`
	UnitAmount  int64             `json:"unit_amount"`
	LookupKey   string            `json:"lookup_key"`
	Metadata    map[string]string `json:"metadata"`
	Active      bool              `json:"active"`
	TaxBehavior string            `json:"tax_behavior"`
	// CurrencyOptions holds the per-currency unit amounts (minor units) of a
	// multi-currency price, keyed by lower-case currency.
	CurrencyOptions map[string]int64 `json:"currency_options,omitempty"`
}

// AmountIn returns the price's amount in currency: UnitAmount for the base
// currency, else the currency_options entry. ok is false when neither exists.
func (p *Price) AmountIn(currency string) (int64, bool) {
	if strings.EqualFold(p.Currency, currency) {
		return p.UnitAmount, true
	}
	v, ok := p.CurrencyOptions[strings.ToLower(currency)]
	return v, ok
}

// FindPriceByLookupKey returns the active Price matching lookupKey, or ErrNotFound.
func FindPriceByLookupKey(ctx context.Context, c *Client, lookupKey string) (*Price, error) {
	listParams := &sdk.PriceListParams{
		LookupKeys: sdk.StringSlice([]string{lookupKey}),
		Active:     sdk.Bool(true),
	}
	listParams.AddExpand("data.currency_options")

	for p, err := range c.sdk.V1Prices.List(ctx, listParams) {
		if err != nil {
			return nil, toAPIError(err)
		}
		return mapPrice(p), nil
	}
	return nil, ErrNotFound
}

func mapPrice(p *sdk.Price) *Price {
	var opts map[string]int64
	for cur, o := range p.CurrencyOptions {
		if opts == nil {
			opts = map[string]int64{}
		}
		opts[strings.ToLower(cur)] = o.UnitAmount
	}
	return &Price{
		CurrencyOptions: opts,
		ID:              p.ID,
		Object:          p.Object,
		Currency:        string(p.Currency),
		UnitAmount:      p.UnitAmount,
		LookupKey:       p.LookupKey,
		Metadata:        p.Metadata,
		Active:          p.Active,
		TaxBehavior:     string(p.TaxBehavior),
	}
}
