package shippingconnect

import (
	"context"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/stretchr/testify/require"
)

func TestStripeSandboxCredentials(t *testing.T) {
	tenant, store := uuid.NewString(), uuid.NewString()
	api := &parameterAPI{}
	s := NewStripeStore(nil, nil, StationWriter{Target: carriersecrets.Development, Stripe: api}, carriersecrets.Development)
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

func TestProductionProvisionerRejectsSandboxKeys(t *testing.T) {
	api := &parameterAPI{}
	writer := StationWriter{Target: carriersecrets.Production, Stripe: api, API: api}
	in := Input{TenantID: uuid.NewString(), StoreID: uuid.NewString(), GrantID: uuid.NewString(), APIKey: "TEST_fixture"}
	require.Equal(t, "invalid_request", writer.Connect(t.Context(), in).Error)
	in.StripeField = "api_key"
	in.APIKey = "rk_test_fixture"
	require.Equal(t, "invalid_request", writer.Connect(t.Context(), in).Error)
	require.Nil(t, api.input)
	scope := carriersecrets.Scope{Domain: "payment", Provider: "stripe", TenantID: in.TenantID, Field: "api_key"}
	store := NewStripeStore(nil, nil, writer, carriersecrets.Production)
	testCtx := carriersecrets.ForStripe(t.Context(), "stripe", in.TenantID, in.StoreID, "test", "api_key")
	liveCtx := carriersecrets.ForStripe(t.Context(), "stripe", in.TenantID, in.StoreID, "live", "api_key")
	_, err := store.Put(testCtx, scope, "rk_live_fixture")
	require.Error(t, err)
	ref, err := store.Put(liveCtx, scope, "rk_live_fixture")
	require.NoError(t, err)
	require.Equal(t, "ssm://"+aws.ToString(api.input.Name), ref)
	require.Contains(t, ref, "/mark8ly/production/tenants/"+in.TenantID+"/payment/"+in.StoreID+"/stripe/live/")
	_, err = store.Get(testCtx, ref)
	require.Error(t, err)
	_, err = store.Get(liveCtx, strings.Replace(ref, "production", "development", 1))
	require.Error(t, err)
}
