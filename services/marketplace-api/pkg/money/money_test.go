package money

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestFormat(t *testing.T) {
	cases := []struct {
		amt, cur, want string
	}{
		{"1110.82", "INR", "₹1,110.82"},
		{"110000", "INR", "₹1,10,000.00"},
		{"45", "USD", "$45.00"},
		{"1234.5", "USD", "$1,234.50"},
		{"45", "GBP", "£45.00"},
		{"1234.56", "EUR", "€1,234.56"},
		{"45", "CAD", "CA$45.00"},
		{"41.67", "AUD", "A$41.67"},
		{"1234.5", "NZD", "NZ$1,234.50"},
		{"-6.72", "AUD", "-A$6.72"},
		{"1234.5", "XYZ", "1,234.50 XYZ"},
		{"-12.3", "USD", "-$12.30"},
		{"899", "inr", "₹899.00"},
	}
	for _, c := range cases {
		if got := Format(decimal.RequireFromString(c.amt), c.cur); got != c.want {
			t.Errorf("Format(%s,%s)=%q want %q", c.amt, c.cur, got, c.want)
		}
	}
	for _, cur := range []string{"AUD", "NZD"} {
		got := Format(decimal.NewFromInt(45), cur)
		t.Logf("%s => %s", cur, got)
		if !strings.Contains(got, "$") || !strings.HasSuffix(got, "45.00") {
			t.Errorf("%s: %q lacks symbol", cur, got)
		}
	}
}
