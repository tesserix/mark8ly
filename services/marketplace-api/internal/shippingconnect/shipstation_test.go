package shippingconnect

import (
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestShipStationProvisioner(t *testing.T) {
	api := &parameterAPI{}
	p := StationWriter{Target: carriersecrets.Development, API: api}
	in := Input{TenantID: "11111111-1111-4111-8111-111111111111", StoreID: "22222222-2222-4222-8222-222222222222", GrantID: "33333333-3333-4333-8333-333333333333", APIKey: "TEST_synthetic"}
	require.Equal(t, "ready", p.Connect(t.Context(), in).Status)
	require.Equal(t, types.ParameterTypeSecureString, api.input.Type)
	require.False(t, aws.ToBool(api.input.Overwrite))
	name := aws.ToString(api.input.Name)
	require.Equal(t, "/mark8ly/development/tenants/"+in.TenantID+"/shipping/"+in.StoreID+"/shipstation/"+in.GrantID+"/api-key", name)
	require.True(t, carriersecrets.StationReferenceMatches("ssm://"+name, in.TenantID, in.StoreID))
	require.False(t, carriersecrets.StationReferenceMatches("ssm://"+name, in.TenantID, in.TenantID))
	in.StoreID = "../other"
	api.input = nil
	require.Equal(t, "invalid_request", p.Connect(t.Context(), in).Error)
	require.Nil(t, api.input)
}

func TestEasyshipProvisioner(t *testing.T) {
	api := &parameterAPI{}
	p := StationWriter{Target: carriersecrets.Development, Easyship: api}
	in := Input{Easyship: true, TenantID: "11111111-1111-4111-8111-111111111111", StoreID: "22222222-2222-4222-8222-222222222222", GrantID: "33333333-3333-4333-8333-333333333333", APIKey: "prod_" + "synthetic"}
	require.Equal(t, "invalid_request", p.Connect(t.Context(), in).Error)
	in.APIKey = "sand_" + "synthetic"
	require.Equal(t, "ready", p.Connect(t.Context(), in).Status)
	require.Equal(t, types.ParameterTypeSecureString, api.input.Type)
	require.False(t, aws.ToBool(api.input.Overwrite))
	ref := "ssm://" + aws.ToString(api.input.Name)
	require.True(t, carriersecrets.EasyshipReferenceMatches(ref, in.TenantID, in.StoreID))
	require.False(t, carriersecrets.EasyshipReferenceMatches(ref, in.TenantID, in.TenantID))
	require.False(t, carriersecrets.StationReferenceMatches(ref, in.TenantID, in.StoreID))
}

func TestEasyshipLivePilot(t *testing.T) {
	const tenant = "a8734fc0-79af-4cfd-8649-1a326dee1ca3"
	const store = "7b34fdba-71aa-4585-879c-1a6fa45022e6"
	const other = "11111111-1111-4111-8111-111111111111"
	for _, tc := range []struct {
		tenant, store string
		allowed       bool
	}{{other, store, false}, {tenant, other, false}, {tenant, store, true}} {
		api := &parameterAPI{}
		p := StationWriter{Target: carriersecrets.Development, Easyship: api}
		in := Input{Easyship: true, TenantID: tc.tenant, StoreID: tc.store, GrantID: other, APIKey: "prod_" + "synthetic"}
		require.Equal(t, tc.allowed, p.Connect(t.Context(), in).Status == "ready")
		if !tc.allowed {
			require.Nil(t, api.input)
		} else {
			require.Contains(t, aws.ToString(api.input.Name), "/development/tenants/"+tenant+"/shipping/"+store+"/easyship/")
		}
		p.Target = carriersecrets.Production
		in.APIKey = "sand_" + "synthetic"
		require.Equal(t, "invalid_request", p.Connect(t.Context(), in).Error)
	}
}
