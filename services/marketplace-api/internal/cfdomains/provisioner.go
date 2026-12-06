// Package cfdomains serves merchants' own domains on AWS through CloudFront
// SaaS Manager: one distribution tenant per domain on the shared multi-tenant
// distribution, with a CloudFront-managed certificate. It replaces k8sprov
// (cert-manager + Istio) behind the same domain.Provisioner contract.
package cfdomains

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	cf "github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront/types"
)

// API is the slice of the CloudFront client this package uses.
type API interface {
	GetDistributionTenantByDomain(context.Context, *cf.GetDistributionTenantByDomainInput, ...func(*cf.Options)) (*cf.GetDistributionTenantByDomainOutput, error)
	CreateDistributionTenant(context.Context, *cf.CreateDistributionTenantInput, ...func(*cf.Options)) (*cf.CreateDistributionTenantOutput, error)
	UpdateDistributionTenant(context.Context, *cf.UpdateDistributionTenantInput, ...func(*cf.Options)) (*cf.UpdateDistributionTenantOutput, error)
	DeleteDistributionTenant(context.Context, *cf.DeleteDistributionTenantInput, ...func(*cf.Options)) (*cf.DeleteDistributionTenantOutput, error)
	GetManagedCertificateDetails(context.Context, *cf.GetManagedCertificateDetailsInput, ...func(*cf.Options)) (*cf.GetManagedCertificateDetailsOutput, error)
}

type Provisioner struct {
	api            API
	distributionID string
	groupID        string
}

func New(api API, distributionID, connectionGroupID string) *Provisioner {
	return &Provisioner{api: api, distributionID: distributionID, groupID: connectionGroupID}
}

type Result struct{ TenantID string }

// Provision makes sure domain has an enabled tenant. Idempotent: a verify
// retried after success, or a domain re-added after removal, reuses the
// tenant rather than colliding with it.
func (p *Provisioner) Provision(ctx context.Context, domain string) (*Result, error) {
	got, err := p.byDomain(ctx, domain)
	if err != nil {
		return nil, err
	}
	if got != nil {
		t := got.DistributionTenant
		if !aws.ToBool(t.Enabled) {
			if err := p.setEnabled(ctx, t, got.ETag, true); err != nil {
				return nil, err
			}
		}
		return &Result{TenantID: aws.ToString(t.Id)}, nil
	}
	out, err := p.api.CreateDistributionTenant(ctx, &cf.CreateDistributionTenantInput{
		DistributionId:    aws.String(p.distributionID),
		ConnectionGroupId: aws.String(p.groupID),
		Name:              aws.String(tenantName(domain)),
		Domains:           []types.DomainItem{{Domain: aws.String(domain)}},
		Enabled:           aws.Bool(true),
		// HTTP validation answered by CloudFront itself: works as soon as the
		// merchant's CNAME points at us, which Verify has already checked.
		ManagedCertificateRequest: &types.ManagedCertificateRequest{
			ValidationTokenHost: types.ValidationTokenHostCloudFront,
			PrimaryDomainName:   aws.String(domain),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("cfdomains: create tenant for %s: %w", domain, err)
	}
	return &Result{TenantID: aws.ToString(out.DistributionTenant.Id)}, nil
}

// CertStatus reports whether the domain's managed certificate is issued.
// Pending is not an error; a validation that timed out or failed is.
func (p *Provisioner) CertStatus(ctx context.Context, domain string) (bool, string, error) {
	got, err := p.byDomain(ctx, domain)
	if err != nil {
		return false, "", err
	}
	if got == nil {
		return false, "", fmt.Errorf("cfdomains: no tenant for %s", domain)
	}
	out, err := p.api.GetManagedCertificateDetails(ctx, &cf.GetManagedCertificateDetailsInput{Identifier: got.DistributionTenant.Id})
	if err != nil {
		return false, "", fmt.Errorf("cfdomains: certificate for %s: %w", domain, err)
	}
	status, arn := types.ManagedCertificateStatus(""), ""
	if d := out.ManagedCertificateDetails; d != nil {
		status, arn = d.CertificateStatus, aws.ToString(d.CertificateArn)
	}
	switch status {
	case types.ManagedCertificateStatusIssued:
		// CloudFront issues the certificate but leaves the tenant on the
		// distribution's default one, so HTTPS fails until it is attached.
		if err := p.attachCertificate(ctx, got, arn); err != nil {
			return false, "", err
		}
		return true, "", nil
	case types.ManagedCertificateStatusPendingValidation, "":
		return false, "Certificate is being issued. Keep the CNAME in place; this usually takes a few minutes.", nil
	default:
		return false, "", fmt.Errorf("cfdomains: certificate for %s is %s; check the CNAME and verify again", domain, status)
	}
}

// Deprovision disables the domain's tenant and deletes it. CloudFront only
// deletes a tenant once the disable has deployed, so a delete refused for
// that reason leaves it disabled (it serves nothing) and is not an error;
// Provision re-enables it if the domain is added again.
func (p *Provisioner) Deprovision(ctx context.Context, domain string) error {
	got, err := p.byDomain(ctx, domain)
	if err != nil || got == nil {
		return err
	}
	t, etag := got.DistributionTenant, got.ETag
	if aws.ToBool(t.Enabled) {
		out, err := p.api.UpdateDistributionTenant(ctx, updateInput(t, etag, false))
		if err != nil {
			return fmt.Errorf("cfdomains: disable tenant for %s: %w", domain, err)
		}
		etag = out.ETag
	}
	_, err = p.api.DeleteDistributionTenant(ctx, &cf.DeleteDistributionTenantInput{Id: t.Id, IfMatch: etag})
	var inUse *types.ResourceInUse
	var notDisabled *types.ResourceNotDisabled
	var precondition *types.PreconditionFailed
	if err != nil && !errors.As(err, &inUse) && !errors.As(err, &notDisabled) && !errors.As(err, &precondition) {
		return fmt.Errorf("cfdomains: delete tenant for %s: %w", domain, err)
	}
	return nil
}

func (p *Provisioner) attachCertificate(ctx context.Context, got *cf.GetDistributionTenantByDomainOutput, arn string) error {
	t := got.DistributionTenant
	if arn == "" || (t.Customizations != nil && t.Customizations.Certificate != nil && aws.ToString(t.Customizations.Certificate.Arn) == arn) {
		return nil
	}
	in := updateInput(t, got.ETag, aws.ToBool(t.Enabled))
	c := types.Customizations{}
	if t.Customizations != nil {
		c = *t.Customizations
	}
	c.Certificate = &types.Certificate{Arn: aws.String(arn)}
	in.Customizations = &c
	if _, err := p.api.UpdateDistributionTenant(ctx, in); err != nil {
		return fmt.Errorf("cfdomains: attach certificate to %s: %w", aws.ToString(t.Id), err)
	}
	return nil
}

func (p *Provisioner) byDomain(ctx context.Context, domain string) (*cf.GetDistributionTenantByDomainOutput, error) {
	out, err := p.api.GetDistributionTenantByDomain(ctx, &cf.GetDistributionTenantByDomainInput{Domain: aws.String(domain)})
	var nf *types.EntityNotFound
	if errors.As(err, &nf) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cfdomains: look up %s: %w", domain, err)
	}
	return out, nil
}

func (p *Provisioner) setEnabled(ctx context.Context, t *types.DistributionTenant, etag *string, on bool) error {
	if _, err := p.api.UpdateDistributionTenant(ctx, updateInput(t, etag, on)); err != nil {
		return fmt.Errorf("cfdomains: enable tenant %s: %w", aws.ToString(t.Id), err)
	}
	return nil
}

// updateInput resends the tenant's own settings: UpdateDistributionTenant
// replaces them, so omitting one would clear it.
func updateInput(t *types.DistributionTenant, etag *string, enabled bool) *cf.UpdateDistributionTenantInput {
	domains := make([]types.DomainItem, 0, len(t.Domains))
	for _, d := range t.Domains {
		domains = append(domains, types.DomainItem{Domain: d.Domain})
	}
	return &cf.UpdateDistributionTenantInput{
		Id: t.Id, IfMatch: etag, Enabled: aws.Bool(enabled),
		DistributionId: t.DistributionId, ConnectionGroupId: t.ConnectionGroupId,
		Domains: domains, Customizations: t.Customizations, Parameters: t.Parameters,
	}
}

// tenantName is the domain with dots as hyphens: tenant names allow letters,
// digits and hyphens, and must be unique, which the domain already is.
func tenantName(domain string) string { return strings.ReplaceAll(domain, ".", "-") }
