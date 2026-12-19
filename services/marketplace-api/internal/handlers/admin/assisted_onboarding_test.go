package admin

import (
	"encoding/json"
	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestAssistedReceiptExposesReferenceOnly(t *testing.T) {
	receipt := toAssistedRequest(&assistedonboarding.Request{ID: "request-ref", TenantID: "private-tenant", ConsentBy: "private-user", Status: "requested"}, nil)
	body, err := json.Marshal(receipt)
	require.NoError(t, err)
	require.Contains(t, string(body), `"id":"request-ref"`)
	require.NotContains(t, string(body), "private-")
}
