package tax

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// FlatCalculator applies a country-default tax rate to line items,
// respecting per-item overrides and category exemptions. Used by
// countries with a uniform VAT/GST rate: GB, DE, FR, IT, ES, NL, AU,
// CA, SG, MY, TH, PH, ID.
//
// Per-item behaviour:
//   - TaxCategory == exempt / zero_rated → item contributes 0 tax
//   - TaxRate > 0                        → use the override rate
//   - otherwise                          → use the calculator's default
//
// Output groups tax lines by distinct rate so a cart with mixed
// standard and reduced-rate items produces two "VAT 20%" and
// "VAT 10%" lines.
type FlatCalculator struct {
	rate        decimal.Decimal
	description string // e.g. "VAT", "GST"
	// inclusive: prices include the tax, which is extracted from them
	// (gross × rate / (1 + rate)) instead of added on top.
	inclusive bool
}

// NewFlatCalculator returns a calculator with rate as the country
// default. description is the human-readable tax-line prefix
// (e.g. "VAT", "GST"). rate is a fraction (0.20 for 20%).
func NewFlatCalculator(rate decimal.Decimal, description string) *FlatCalculator {
	return &FlatCalculator{
		rate:        rate,
		description: description,
	}
}

// NewInclusiveFlatCalculator is NewFlatCalculator for a country whose
// prices include the tax.
func NewInclusiveFlatCalculator(rate decimal.Decimal, description string) *FlatCalculator {
	return &FlatCalculator{rate: rate, description: description, inclusive: true}
}

func (c *FlatCalculator) ProviderName() string { return "flat" }

// taxOn is the tax in or on amount at rate, rounded half-up to the cent.
func (c *FlatCalculator) taxOn(amount, rate decimal.Decimal) decimal.Decimal {
	if c.inclusive {
		return amount.Mul(rate).Div(decimal.NewFromInt(1).Add(rate)).Round(2)
	}
	return amount.Mul(rate).Round(2)
}

// label is the tax line text: "GST 10% on items", or "GST 10% included in
// items" when the prices include it.
func (c *FlatCalculator) label(rate decimal.Decimal, what string) string {
	pct := rate.Mul(decimal.NewFromInt(100)).String()
	if c.inclusive {
		return fmt.Sprintf("%s %s%% included in %s", c.description, pct, what)
	}
	return fmt.Sprintf("%s %s%% on %s", c.description, pct, what)
}

func (c *FlatCalculator) Calculate(_ context.Context, in TaxRequest) (*TaxBreakdown, error) {
	if len(in.Items) == 0 {
		return &TaxBreakdown{TaxTotal: decimal.Zero, Inclusive: c.inclusive}, nil
	}

	// Aggregate item tax by effective rate so we emit one line per
	// distinct rate seen across the cart.
	byRate := map[string]*struct {
		rate   decimal.Decimal
		amount decimal.Decimal
	}{}

	taxableItemsSubtotal := decimal.Zero

	for _, item := range in.Items {
		if item.IsExempt() {
			continue
		}
		rate := c.rate
		if item.TaxRate.GreaterThan(decimal.Zero) {
			rate = item.TaxRate
		}
		if rate.IsZero() {
			continue
		}
		lineTotal := item.Amount.Mul(decimal.NewFromInt(int64(item.Quantity)))
		taxableItemsSubtotal = taxableItemsSubtotal.Add(lineTotal)
		lineTax := c.taxOn(lineTotal, rate)
		key := rate.String()
		if a, ok := byRate[key]; ok {
			a.amount = a.amount.Add(lineTax)
		} else {
			byRate[key] = &struct {
				rate   decimal.Decimal
				amount decimal.Decimal
			}{rate: rate, amount: lineTax}
		}
	}

	total := decimal.Zero
	lines := make([]TaxLine, 0, len(byRate)+1)
	for _, a := range byRate {
		lines = append(lines, TaxLine{
			Description: c.label(a.rate, "items"),
			Rate:        a.rate,
			Amount:      a.amount,
		})
		total = total.Add(a.amount)
	}

	// Shipping always taxed at the country-default rate when any items
	// in the cart are taxable. If every item is exempt, shipping is too.
	if in.ShippingAmount.GreaterThan(decimal.Zero) &&
		taxableItemsSubtotal.GreaterThan(decimal.Zero) &&
		c.rate.GreaterThan(decimal.Zero) {
		shippingTax := c.taxOn(in.ShippingAmount, c.rate)
		lines = append(lines, TaxLine{
			Description: c.label(c.rate, "shipping"),
			Rate:        c.rate,
			Amount:      shippingTax,
		})
		total = total.Add(shippingTax)
	}

	return &TaxBreakdown{
		TaxTotal:  total,
		Lines:     lines,
		Inclusive: c.inclusive,
	}, nil
}
