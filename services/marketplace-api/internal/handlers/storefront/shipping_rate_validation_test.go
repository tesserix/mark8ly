package storefront

import (
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/require"
)

func TestRateValidationChecksEveryParcel(t *testing.T) {
	good := shippingRateItemRequest{Quantity: 1, WeightGrams: 500}
	req := shippingRatesRequest{ShipTo: shippingRateAddressRequest{Line1: "1 Street", City: "Sydney", CountryCode: "AU"}, Items: []shippingRateItemRequest{good, good}}
	require.NoError(t, binding.Validator.ValidateStruct(req))
	req.Items[1].WeightGrams = 0
	require.Error(t, binding.Validator.ValidateStruct(req))
	req.Items[1] = good
	req.Items[0].Quantity = -1
	require.Error(t, binding.Validator.ValidateStruct(req))
}
