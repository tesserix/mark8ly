package shippingconnect

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/stretchr/testify/require"
)

func TestStripeSandboxCredentials(t *testing.T) {
	tenant, store := uuid.NewString(), uuid.NewString()
	api := &parameterAPI{}
	s := NewSandboxStore(nil, nil, StationWriter{Stripe: api})
	scope := carriersecrets.Scope{Provider: "stripe", Domain: "payment", TenantID: tenant, Field: "api_key"}
	ctx := carriersecrets.ForStripe(t.Context(), "stripe", tenant, store, "test", "api_key")
	for _, bad := range []string{"pk_test_dummy", "sk_live_dummy", "whsec_dummy", "rk_test_\ninvalid"} {
		_, err := s.Put(ctx, scope, bad)
		require.Error(t, err)
		require.Nil(t, api.input)
	}
	ref, err := s.Put(ctx, scope, "rk_test_synthetic")
	require.NoError(t, err)
	require.Equal(t, "ssm://"+aws.ToString(api.input.Name), ref)
	require.Contains(t, ref, "/"+tenant+"/payment/"+store+"/stripe/test/")
	require.False(t, aws.ToBool(api.input.Overwrite))
	for _, bad := range []context.Context{t.Context(), carriersecrets.ForStripe(t.Context(), "stripe", tenant, uuid.NewString(), "test", "api_key"), carriersecrets.ForStripe(t.Context(), "stripe", tenant, store, "test", "webhook_secret")} {
		_, err = s.Get(bad, ref)
		require.ErrorContains(t, err, "scope")
	}
	scope.Field = "webhook_secret"
	hook, err := s.Put(carriersecrets.ForStripe(t.Context(), "stripe", tenant, store, "test", "webhook_secret"), scope, "whsec_synthetic")
	require.NoError(t, err)
	require.NotEqual(t, hook, ref)
	require.Error(t, s.Destroy(ctx, ref))
}
