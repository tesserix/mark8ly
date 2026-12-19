package shippingconnect

import (
	"context"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"strings"
)

// StationWriter is only served behind an IAM-authenticated function URL.
// The admin API derives the store and tenant from its authenticated session.
type StationWriter struct {
	API, Stripe, Easyship ParameterWriter
	Target                carriersecrets.CredentialTarget
}

func (s StationWriter) Connect(ctx context.Context, in Input) Output {
	name, err := s.Target.StationParameter(in.TenantID, in.StoreID, in.GrantID)
	writer := s.API
	if in.Easyship {
		mode, prefix := "test", "sand_"
		if strings.HasPrefix(in.APIKey, "prod_") {
			mode, prefix = "live", "prod_"
		}
		if !s.Target.AllowsEasyship(in.TenantID, in.StoreID, mode) || in.StripeField != "" || !strings.HasPrefix(in.APIKey, prefix) || len(in.APIKey) <= len(prefix) {
			return Output{Error: "invalid_request"}
		}
		name, err = s.Target.EasyshipParameter(in.TenantID, in.StoreID, in.GrantID)
		writer = s.Easyship
	}
	if in.StripeField != "" {
		if !ValidStripeValue(s.Target, in.StripeField, in.APIKey) {
			return Output{Error: "invalid_request"}
		}
		name, err = s.Target.StripeParameter(in.TenantID, in.StoreID, in.GrantID, in.StripeField)
		writer = s.Stripe
	}
	if s.Target == carriersecrets.Production && in.StripeField == "" && strings.HasPrefix(strings.ToUpper(in.APIKey), "TEST_") {
		return Output{Error: "invalid_request"}
	}
	if writer == nil || err != nil || !ValidKey(in.APIKey) {
		return Output{Error: "invalid_request"}
	}
	_, err = writer.PutParameter(ctx, &ssm.PutParameterInput{Name: aws.String(name), Value: aws.String(in.APIKey), Type: types.ParameterTypeSecureString, Overwrite: aws.Bool(false), Tier: types.ParameterTierStandard})
	if err != nil {
		return Output{Error: "storage_failed"}
	}
	return Output{Status: "ready"}
}
