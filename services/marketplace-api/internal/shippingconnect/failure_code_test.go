package shippingconnect

import (
	"errors"
	"fmt"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/stretchr/testify/require"
)

func TestVerifyFailureCode(t *testing.T) {
	require.Equal(t, "address_mismatch", verifyFailureCode(fmt.Errorf("wrap: %w", &shipping.ShippitAddressMismatch{Fields: []string{"state"}})))
	require.Equal(t, "key_rejected", verifyFailureCode(&shipping.ShippitHTTPError{Status: 401}))
	require.Equal(t, "key_rejected", verifyFailureCode(&shipping.ShippitHTTPError{Status: 403}))
	require.Equal(t, "provider_unavailable", verifyFailureCode(&shipping.ShippitHTTPError{Status: 500}))
	require.Equal(t, "verification_failed", verifyFailureCode(errors.New("shippit: invalid provider response")))
	require.Equal(t, []string{"state"}, mismatchFields(&shipping.ShippitAddressMismatch{Fields: []string{"state"}}))
}

func TestKnownFieldsDropsAnythingElse(t *testing.T) {
	require.Equal(t, []string{"suburb", "postcode"}, knownFields([]string{"suburb", "1 Martin Place", "postcode"}))
}
