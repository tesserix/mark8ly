package shippingconnect

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/stretchr/testify/require"
)

type parameterAPI struct {
	input *ssm.PutParameterInput
	err   error
}

func (p *parameterAPI) PutParameter(_ context.Context, in *ssm.PutParameterInput, _ ...func(*ssm.Options)) (*ssm.PutParameterOutput, error) {
	p.input = in
	return &ssm.PutParameterOutput{Version: 1}, p.err
}
func TestProvisionerWritesOnlyEncryptedImmutableTenantParameter(t *testing.T) {
	api := &parameterAPI{}
	scope := Scope{TenantID: "11111111-1111-4111-8111-111111111111", StoreID: "22222222-2222-4222-8222-222222222222", WarehouseID: "33333333-3333-4333-8333-333333333333", Generation: "44444444-4444-4444-8444-444444444444", Mode: "test"}
	ref, err := WriteKey(t.Context(), api, "development", scope, "synthetic-secret")
	require.NoError(t, err)
	require.Equal(t, "ssm:///mark8ly/development/tenants/"+scope.TenantID+"/shipping/"+scope.StoreID+"/"+scope.WarehouseID+"/shippit/test/"+scope.Generation+"/api-key", ref)
	require.Equal(t, types.ParameterTypeSecureString, api.input.Type)
	require.False(t, aws.ToBool(api.input.Overwrite))
	require.Equal(t, "synthetic-secret", aws.ToString(api.input.Value))
	api.err = errors.New("provider accidentally echoed synthetic-secret")
	_, err = WriteKey(t.Context(), api, "development", scope, "synthetic-secret")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "synthetic-secret")
}
func TestProvisionerRejectsPathInjectionModeAndInvalidKeys(t *testing.T) {
	for _, change := range []func(*Scope){func(s *Scope) { s.TenantID = "../other" }, func(s *Scope) { s.StoreID = "*" }, func(s *Scope) { s.WarehouseID = "" }, func(s *Scope) { s.Generation = "bad" }, func(s *Scope) { s.Mode = "live" }} {
		scope := Scope{TenantID: "11111111-1111-4111-8111-111111111111", StoreID: "22222222-2222-4222-8222-222222222222", WarehouseID: "33333333-3333-4333-8333-333333333333", Generation: "44444444-4444-4444-8444-444444444444", Mode: "test"}
		change(&scope)
		api := &parameterAPI{}
		_, err := WriteKey(t.Context(), api, "development", scope, "synthetic-secret")
		require.Error(t, err)
		require.Nil(t, api.input)
	}
	for _, key := range []string{"", " key", "key value", "key\tvalue", "key\n", strings.Repeat("x", 4097)} {
		api := &parameterAPI{}
		_, err := WriteKey(t.Context(), api, "development", Scope{TenantID: "11111111-1111-4111-8111-111111111111", StoreID: "22222222-2222-4222-8222-222222222222", WarehouseID: "33333333-3333-4333-8333-333333333333", Generation: "44444444-4444-4444-8444-444444444444", Mode: "test"}, key)
		require.Error(t, err)
		require.Nil(t, api.input)
	}
}
