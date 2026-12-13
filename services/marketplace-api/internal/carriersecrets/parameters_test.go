package carriersecrets

import (
	"context"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/stretchr/testify/require"
	"testing"
)

type parameterReaderStub struct {
	calls int
	input *ssm.GetParameterInput
	kind  types.ParameterType
}

func (s *parameterReaderStub) GetParameter(_ context.Context, in *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	s.calls++
	s.input = in
	return &ssm.GetParameterOutput{Parameter: &types.Parameter{Type: s.kind, Value: aws.String("synthetic-sandbox-credential")}}, nil
}
func TestParameterSecretsResolveOnlyAllowlistedSecureStrings(t *testing.T) {
	reader := &parameterReaderStub{kind: types.ParameterTypeSecureString}
	store := NewParameterReader(NewInlineStore(crypto.NoopEncryptor{}), reader, []string{"/mark8ly/dev/shipping/shipengine/api-key"})
	value, err := store.Get(t.Context(), "ssm:///mark8ly/dev/shipping/shipengine/api-key")
	require.NoError(t, err)
	require.Equal(t, "synthetic-sandbox-credential", value)
	require.True(t, aws.ToBool(reader.input.WithDecryption))
	_, err = store.Get(t.Context(), "ssm:///mark8ly/prod/shipping/shipengine/api-key")
	require.Error(t, err)
	require.Equal(t, 1, reader.calls)
	require.Error(t, store.Destroy(t.Context(), "ssm:///mark8ly/dev/shipping/shipengine/api-key"))
	reader.kind = types.ParameterTypeString
	_, err = store.Get(t.Context(), "ssm:///mark8ly/dev/shipping/shipengine/api-key")
	require.Error(t, err)
}
