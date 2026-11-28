package storefront

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestSaneClientAmounts(t *testing.T) {
	d := decimal.RequireFromString
	require.True(t, saneClientAmounts(nil, d("0"), d("135.50"), d("1000000000.01"), d("9999999999.99")))
	for _, bad := range []string{"-0.01", "10000000000", "9999999999.995", "1e13", "1e-13", "1e999999999"} {
		require.False(t, saneClientAmounts(nil, d(bad)), bad)
	}
	rate := d("1e999999999")
	require.False(t, saneClientAmounts([]CheckoutItemRequest{{UnitPrice: d("1"), LineTotal: d("1"), TaxRateOverride: &rate}}))
}
