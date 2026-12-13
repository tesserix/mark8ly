package shipping

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestShippitSandboxParametersAreBoundToTenantStoreAndWarehouse(t *testing.T) {
	tenant, store, warehouse := uuid.NewString(), uuid.NewString(), uuid.NewString()
	name := ShippitSandboxParameter(tenant, store, warehouse)
	raw, _ := json.Marshal([]string{name})
	catalog, err := NewShippitSandboxCatalog(string(raw))
	require.NoError(t, err)
	require.Equal(t, []string{name}, catalog.Parameters())
	require.Equal(t, "ssm://"+name, catalog.Reference(tenant, store, warehouse))
	require.Empty(t, catalog.Reference(uuid.NewString(), store, warehouse))
	require.Empty(t, catalog.Reference(tenant, uuid.NewString(), warehouse))
	require.Empty(t, catalog.Reference(tenant, store, uuid.NewString()))
	for _, bad := range []string{"/mark8ly/*", name + "/../other", name + "*", "/mark8ly/production/tenants/" + tenant + "/api-key", name + " ", "plaintext"} {
		raw, _ := json.Marshal([]string{bad})
		_, err := NewShippitSandboxCatalog(string(raw))
		require.Error(t, err)
	}
	raw, _ = json.Marshal([]string{name, name})
	_, err = NewShippitSandboxCatalog(string(raw))
	require.Error(t, err)
}
