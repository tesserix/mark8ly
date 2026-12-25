package tax

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// NewCalculator is a factory that returns the correct Calculator for the given
// strategy string. Accepted strategies:
//
//   - "flat"      — FlatCalculator; rate must be non-nil. pricesIncludeTax
//     (supported_countries.prices_include_tax) extracts the tax from the
//     prices instead of adding it; the other strategies ignore it.
//   - "india_gst" — IndiaGSTCalculator; rate and taxjarAPIKey are ignored
//   - "taxjar"    — TaxJarCalculator; taxjarAPIKey is required, taxjarMode
//     selects live vs sandbox
func NewCalculator(strategy string, rate *float64, countryCode string, pricesIncludeTax bool, taxjarAPIKey string, taxjarMode string) (Calculator, error) {
	switch strategy {
	case "flat":
		if rate == nil {
			return nil, fmt.Errorf("tax: flat strategy requires a rate")
		}
		// supported_countries.tax_rate is stored as a percentage (10.00
		// for AU GST = 10%). FlatCalculator multiplies its internal rate
		// directly into the line / shipping totals, so we must convert
		// to a fraction here. The previous code stored the raw
		// percentage and let checkout_ext.go pre-divide the per-item
		// rates — but flat.go's shipping-tax branch uses the
		// calculator's internal rate, so a $12.95 AU shipping line was
		// being taxed at 10× (1000%) and dropping a ~$130 phantom
		// shipping tax onto every order.
		r := decimal.NewFromFloat(*rate).Div(decimal.NewFromInt(100))
		// The name only: FlatCalculator appends "N% on items", so putting the
		// rate here too printed "Tax 10% 10% on items" on invoices.
		if pricesIncludeTax {
			return NewInclusiveFlatCalculator(r, TaxName(countryCode)), nil
		}
		return NewFlatCalculator(r, TaxName(countryCode)), nil

	case "india_gst":
		return NewIndiaGSTCalculator(), nil

	case "taxjar":
		if taxjarAPIKey == "" {
			return nil, fmt.Errorf("tax: taxjar strategy requires an API key")
		}
		return NewTaxJarCalculator(taxjarAPIKey, taxjarMode), nil

	default:
		return nil, fmt.Errorf("tax: unknown strategy %q", strategy)
	}
}

// TaxName is the name buyers know their sales tax by, used as the label on
// flat-rate tax lines ("GST 10% on items"). Unlisted countries get "Tax".
func TaxName(countryCode string) string {
	switch strings.ToUpper(strings.TrimSpace(countryCode)) {
	case "AU", "NZ", "IN", "SG":
		return "GST"
	case "GB", "IE", "FR", "DE", "IT", "NL", "ES", "BE",
		"AT", "BG", "HR", "CY", "CZ", "DK", "EE", "FI", "GR", "HU", "LV", "LT", "LU", "MT", "PL", "PT", "RO", "SK", "SI", "SE",
		"NO", "CH", "AE", "TH":
		return "VAT"
	default:
		return "Tax"
	}
}

// IncludesLabel is the line shown for tax already inside the prices:
// "Includes GST", "Includes VAT", else "Includes tax".
func IncludesLabel(countryCode string) string {
	if n := TaxName(countryCode); n != "Tax" {
		return "Includes " + n
	}
	return "Includes tax"
}
