package shippingconnect

import (
	"context"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
)

// StationWriter is only served behind an IAM-authenticated function URL.
// The admin API derives the store and tenant from its authenticated session.
type StationWriter struct{ API ParameterWriter }

func (s StationWriter) Connect(ctx context.Context, in Input) Output {
	name, err := carriersecrets.StationParameter(in.TenantID, in.StoreID, in.GrantID)
	if err != nil || !ValidKey(in.APIKey) {
		return Output{Error: "invalid_request"}
	}
	_, err = s.API.PutParameter(ctx, &ssm.PutParameterInput{Name: aws.String(name), Value: aws.String(in.APIKey), Type: types.ParameterTypeSecureString, Overwrite: aws.Bool(false), Tier: types.ParameterTierStandard})
	if err != nil {
		return Output{Error: "storage_failed"}
	}
	return Output{Status: "ready"}
}
