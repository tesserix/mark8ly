// Package money formats amounts for customer-facing copy (emails, receipts).
package money

import (
	"strings"

	"github.com/shopspring/decimal"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

// locales picks the digit-grouping and symbol style per currency. EUR uses
// en-IE so the decimal separator stays a point, as on the storefront.
var locales = map[string]language.Tag{
	"INR": language.MustParse("en-IN"),
	"AUD": language.MustParse("en-AU"),
	"NZD": language.MustParse("en-NZ"),
	"USD": language.MustParse("en-US"),
	"CAD": language.MustParse("en-CA"),
	"GBP": language.MustParse("en-GB"),
	"EUR": language.MustParse("en-IE"),
}

// prefixes names the dollar a buyer paid in, as the storefront and admin do:
// en-AU alone would print plain "$" for AUD, indistinguishable from USD.
var prefixes = map[string]string{"AUD": "A$", "NZD": "NZ$", "CAD": "CA$", "HKD": "HK$", "SGD": "S$"}

// Format renders amount with the currency's symbol and exactly two decimals,
// e.g. "₹1,10,000.00". An unknown currency renders as "1,234.56 XYZ".
func Format(amount decimal.Decimal, currencyCode string) string {
	code := strings.ToUpper(strings.TrimSpace(currencyCode))
	amount = amount.Round(2)
	tag, ok := locales[code]
	if !ok {
		p := message.NewPrinter(language.English)
		s := p.Sprint(number.Decimal(amount.InexactFloat64(), number.MinFractionDigits(2), number.MaxFractionDigits(2)))
		return strings.TrimSpace(s + " " + code)
	}
	unit, err := currency.ParseISO(code)
	if err != nil {
		return amount.StringFixed(2) + " " + code
	}
	// x/text's currency formatter pads the symbol with a space and puts the
	// sign after it, so format symbol and number separately.
	pr := message.NewPrinter(tag)
	sign := ""
	if amount.IsNegative() {
		sign = "-"
	}
	num := pr.Sprint(number.Decimal(amount.Abs().InexactFloat64(), number.MinFractionDigits(2), number.MaxFractionDigits(2)))
	symbol, ok := prefixes[code]
	if !ok {
		symbol = pr.Sprint(currency.Symbol(unit))
	}
	return sign + symbol + num
}
