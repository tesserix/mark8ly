package carriersecrets

import (
	"context"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/aws-sdk-go-v2/service/sts/types"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

type tenantSTS struct{ in *sts.AssumeRoleInput }

func (s *tenantSTS) AssumeRole(_ context.Context, in *sts.AssumeRoleInput, _ ...func(*sts.Options)) (*sts.AssumeRoleOutput, error) {
	s.in = in
	return &sts.AssumeRoleOutput{Credentials: &types.Credentials{AccessKeyId: aws.String("synthetic-access"), SecretAccessKey: aws.String("synthetic-secret"), SessionToken: aws.String("synthetic-session")}}, nil
}
func TestTenantCredentialReadUsesExactResourceSessionPolicy(t *testing.T) {
	stsAPI := &tenantSTS{}
	name := "/mark8ly/development/tenants/11111111-1111-4111-8111-111111111111/shipping/22222222-2222-4222-8222-222222222222/33333333-3333-4333-8333-333333333333/shippit/test/44444444-4444-4444-8444-444444444444/api-key"
	_, err := TenantParameterConfig(t.Context(), stsAPI, "arn:aws:iam::737498657979:role/shippit-reader", "ap-south-1", "737498657979", "development", name)
	require.NoError(t, err)
	require.Contains(t, aws.ToString(stsAPI.in.Policy), "kms:EncryptionContext:PARAMETER_ARN")
	require.Contains(t, aws.ToString(stsAPI.in.Policy), "arn:aws:ssm:ap-south-1:737498657979:parameter"+name)
	for _, bad := range []string{strings.Replace(name, "development", "production", 1), name + "/../other", strings.Replace(name, "11111111-1111-4111-8111-111111111111", "*", 1), "/mark8ly/development/application/key"} {
		stsAPI.in = nil
		_, err = TenantParameterConfig(t.Context(), stsAPI, "role", "ap-south-1", "737498657979", "development", bad)
		require.Error(t, err)
		require.Nil(t, stsAPI.in)
	}
}

func TestTenantCredentialReferenceCannotBeUsedByAnotherStoreOrWarehouse(t *testing.T) {
	tenant, store, warehouse := "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", "33333333-3333-4333-8333-333333333333"
	ref := "ssm:///mark8ly/development/tenants/" + tenant + "/shipping/" + store + "/" + warehouse + "/shippit/test/44444444-4444-4444-8444-444444444444/api-key"
	require.NoError(t, ValidateTenantShippingReference(ref, tenant, store, warehouse))
	require.Error(t, ValidateTenantShippingReference(ref, store, store, warehouse))
	require.Error(t, ValidateTenantShippingReference(ref, tenant, tenant, warehouse))
	require.Error(t, ValidateTenantShippingReference(ref, tenant, store, store))
	s := NewTenantParameterReader(nil, nil, "", "", "", "")
	_, err := s.Put(t.Context(), Scope{Provider: "shippit"}, "synthetic-private-key")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "synthetic-private-key")
}

func TestProductionCredentialSessionsBoundToStageAndRole(t *testing.T) {
	api := &tenantSTS{}
	name := "/mark8ly/production/tenants/11111111-1111-4111-8111-111111111111/payment/22222222-2222-4222-8222-222222222222/stripe/live/33333333-3333-4333-8333-333333333333/api_key"
	role := "arn:aws:iam::838547582458:role/mark8ly-production-stripe-live-reader"
	_, err := TenantParameterConfig(t.Context(), api, role, "ap-south-1", "838547582458", "production", name)
	require.NoError(t, err)
	require.Contains(t, aws.ToString(api.in.Policy), "parameter"+name)
	for _, bad := range []string{strings.Replace(name, "live", "test", 1), strings.Replace(name, "production", "development", 1), name + "/extra"} {
		api.in = nil
		_, err = TenantParameterConfig(t.Context(), api, role, "ap-south-1", "838547582458", "production", bad)
		require.Error(t, err)
		require.Nil(t, api.in)
	}
	for _, bad := range []string{strings.Replace(role, "reader", "writer", 1), strings.Replace(role, "stripe-live", "shipstation", 1)} {
		_, err = TenantParameterConfig(t.Context(), api, bad, "ap-south-1", "838547582458", "production", name)
		require.Error(t, err)
		require.Nil(t, api.in)
	}
}
