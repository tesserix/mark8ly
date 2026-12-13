package storefront

import (
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestCheckoutCannotSubstituteAnotherConnectionOrCarrier(t *testing.T) {
	selected := shipping.EncodeSelection("mark8ly_shipengine", "se-platform", "standard")
	rates := []shipping.Rate{{Service: selected, Price: decimal.NewFromInt(12), CurrencyCode: "AUD"}}
	price, ok := selectShippingPrice(rates, selected, decimal.Zero, nil, decimal.Zero, "AUD")
	require.True(t, ok)
	require.Equal(t, "12", price.String())
	for _, unavailable := range []string{
		shipping.EncodeSelection("shipengine", "se-merchant", "standard"),
		shipping.EncodeSelection("mark8ly_shipengine", "se-other", "standard"),
		shipping.EncodeSelection("mark8ly_shipengine", "se-platform", "express"),
	} {
		_, ok = selectShippingPrice(rates, unavailable, decimal.Zero, nil, decimal.Zero, "AUD")
		require.False(t, ok, "must not silently charge the first available rate")
	}
}

func TestSplitOriginsNeverCombineDifferentCarrierAccounts(t *testing.T) {
	rate := shipping.Rate{Carrier: "auspost", Service: "standard", CarrierID: "se-one", Price: decimal.NewFromInt(5), CurrencyCode: "AUD"}
	other := rate
	other.CarrierID = "se-two"
	require.Empty(t, combineOriginRates([][]shipping.Rate{{rate}, {other}}))
}
