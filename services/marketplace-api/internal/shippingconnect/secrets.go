// Package shippingconnect owns the private Shippit credential provisioning boundary.
package shippingconnect

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
)

type Scope struct{ TenantID, StoreID, WarehouseID, Generation, Mode string }

func (s Scope) Parameter(stage string) (string, error) {
	if stage != "development" || s.Mode != "test" {
		return "", errors.New("shippit: only development staging connections are enabled")
	}
	for _, id := range []string{s.TenantID, s.StoreID, s.WarehouseID, s.Generation} {
		u, err := uuid.Parse(id)
		if err != nil || u == uuid.Nil || u.String() != id {
			return "", errors.New("shippit: invalid credential scope")
		}
	}
	return fmt.Sprintf("/mark8ly/%s/tenants/%s/shipping/%s/%s/shippit/%s/%s/api-key", stage, s.TenantID, s.StoreID, s.WarehouseID, s.Mode, s.Generation), nil
}
func ValidKey(key string) bool {
	if key == "" || len(key) > 4096 {
		return false
	}
	for _, char := range key {
		if char < 33 || char > 126 {
			return false
		}
	}
	return true
}

type ParameterWriter interface {
	PutParameter(context.Context, *ssm.PutParameterInput, ...func(*ssm.Options)) (*ssm.PutParameterOutput, error)
}

// WriteKey runs only in the private provisioner; application roles cannot write SSM.
func WriteKey(ctx context.Context, api ParameterWriter, stage string, scope Scope, key string) (string, error) {
	name, err := scope.Parameter(stage)
	if err != nil {
		return "", err
	}
	if !ValidKey(key) || api == nil {
		return "", errors.New("shippit: invalid credential")
	}
	_, err = api.PutParameter(ctx, &ssm.PutParameterInput{Name: aws.String(name), Value: aws.String(key), Type: types.ParameterTypeSecureString, Overwrite: aws.Bool(false), Tier: types.ParameterTierStandard})
	if err != nil {
		return "", errors.New("shippit: credential storage unavailable")
	}
	return "ssm://" + name, nil
}

// ScopedWriter narrows the control-plane writer role to one derived parameter per call.
type ScopedWriter struct {
	API                          carriersecrets.RoleAssumer
	Role, Region, Account, Stage string
}

func (s ScopedWriter) PutParameter(ctx context.Context, in *ssm.PutParameterInput, _ ...func(*ssm.Options)) (*ssm.PutParameterOutput, error) {
	if in == nil || in.Type != types.ParameterTypeSecureString || aws.ToBool(in.Overwrite) {
		return nil, errors.New("shippit: invalid encrypted write")
	}
	cfg, err := carriersecrets.ParameterSession(ctx, s.API, s.Role, s.Region, s.Account, s.Stage, aws.ToString(in.Name), "ssm:PutParameter")
	if err != nil {
		return nil, errors.New("shippit: provisioning session unavailable")
	}
	out, err := ssm.NewFromConfig(cfg).PutParameter(ctx, in)
	if err != nil {
		return nil, errors.New("shippit: encrypted write unavailable")
	}
	return out, nil
}
