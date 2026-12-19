package storefront

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConnectedEasyshipDefault(t *testing.T) {
	require.True(t, eligibleShippingConnection("easyship", nil))
	require.True(t, eligibleShippingConnection("shipengine", []string{"shipengine"}))
	require.False(t, eligibleShippingConnection("shipengine", nil))
}
