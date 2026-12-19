package storefront

import (
	"testing"

	"github.com/mark8ly/marketplace-api/internal/delivery"
	"github.com/stretchr/testify/require"
)

func TestConnectedEasyshipDefault(t *testing.T) {
	for _, tc := range []struct {
		mode                             string
		manual, managed, easyship, other bool
	}{
		{ownMode, false, false, true, false},
		{ownMode, false, true, true, true},
		{ownMode, true, true, false, false},
		{"carrier", false, false, true, true},
	} {
		settings := delivery.Settings{Mode: tc.mode, ManualDelivery: tc.manual}
		require.Equal(t, tc.easyship, offerConnection(settings, tc.managed, "easyship"))
		require.Equal(t, tc.other, offerConnection(settings, tc.managed, "shipengine"))
	}
}
