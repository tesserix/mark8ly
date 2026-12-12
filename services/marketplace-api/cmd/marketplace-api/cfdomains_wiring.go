package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/mark8ly/marketplace-api/internal/cfdomains"
	"github.com/mark8ly/marketplace-api/internal/domain"
	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/ssmsecrets"
)

// newCloudFrontDomains reads the multi-tenant distribution and connection
// group ids SST writes to param, and returns a provisioner for them.
func newCloudFrontDomains(ctx context.Context, param string) (domain.Provisioner, string, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("aws config: %w", err)
	}
	out, err := ssm.NewFromConfig(cfg).GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(param)})
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", param, err)
	}
	var ids struct {
		DistributionID    string `json:"distributionId"`
		ConnectionGroupID string `json:"connectionGroupId"`
	}
	if err := json.Unmarshal([]byte(aws.ToString(out.Parameter.Value)), &ids); err != nil || ids.DistributionID == "" || ids.ConnectionGroupID == "" {
		return nil, "", fmt.Errorf("%s: want {distributionId, connectionGroupId}: %v", param, err)
	}
	// CloudFront's control plane lives in us-east-1.
	cf := cloudfront.NewFromConfig(cfg, func(o *cloudfront.Options) { o.Region = "us-east-1" })
	group, err := cf.GetConnectionGroup(ctx, &cloudfront.GetConnectionGroupInput{Identifier: aws.String(ids.ConnectionGroupID)})
	if err != nil {
		return nil, "", fmt.Errorf("cloudfront connection group: %w", err)
	}
	return cfDomainsAdapter{cfdomains.New(cf, ids.DistributionID, ids.ConnectionGroupID)}, aws.ToString(group.ConnectionGroup.RoutingEndpoint), nil
}

type cfDomainsAdapter struct{ p *cfdomains.Provisioner }

func (a cfDomainsAdapter) Provision(ctx context.Context, d string) (*domain.ProvisionResult, error) {
	res, err := a.p.Provision(ctx, d)
	if err != nil {
		return nil, err
	}
	// The column held the cert-manager Secret name on GKE; here, the tenant id.
	return &domain.ProvisionResult{CertSecretName: res.TenantID}, nil
}

func (a cfDomainsAdapter) Deprovision(ctx context.Context, d string) error {
	return a.p.Deprovision(ctx, d)
}

func (a cfDomainsAdapter) CertStatus(ctx context.Context, d string) (bool, string, error) {
	return a.p.CertStatus(ctx, d)
}

// newSSMSecrets returns the SSM-backed store for app credentials and
// break-glass logins.
func newSSMSecrets(ctx context.Context, prefix string) (*ssmsecrets.Client, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("aws config: %w", err)
	}
	return ssmsecrets.New(ssm.NewFromConfig(cfg), prefix), nil
}

// newSESEmail returns the SES sender for marketplace mail (billing, store
// notifications, campaigns) when EMAIL_PRIMARY_PROVIDER=ses.
func newSESEmail(ctx context.Context) (*email.SESSender, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("aws config: %w", err)
	}
	return email.NewSESSender(sesv2.NewFromConfig(cfg)), nil
}
