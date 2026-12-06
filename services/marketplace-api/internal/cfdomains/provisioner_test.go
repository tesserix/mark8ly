package cfdomains

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cf "github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront/types"
)

// fakeAPI holds tenants by domain, the way CloudFront answers GetDistributionTenantByDomain.
type fakeAPI struct {
	tenants  map[string]*types.DistributionTenant
	certs    map[string]types.ManagedCertificateStatus
	creates  []*cf.CreateDistributionTenantInput
	deleted  []string
	disabled []string
}

func newFake() *fakeAPI {
	return &fakeAPI{tenants: map[string]*types.DistributionTenant{}, certs: map[string]types.ManagedCertificateStatus{}}
}

func (f *fakeAPI) GetDistributionTenantByDomain(_ context.Context, in *cf.GetDistributionTenantByDomainInput, _ ...func(*cf.Options)) (*cf.GetDistributionTenantByDomainOutput, error) {
	t, ok := f.tenants[*in.Domain]
	if !ok {
		return nil, &types.EntityNotFound{}
	}
	return &cf.GetDistributionTenantByDomainOutput{DistributionTenant: t, ETag: aws.String("e1")}, nil
}

func (f *fakeAPI) CreateDistributionTenant(_ context.Context, in *cf.CreateDistributionTenantInput, _ ...func(*cf.Options)) (*cf.CreateDistributionTenantOutput, error) {
	f.creates = append(f.creates, in)
	d := *in.Domains[0].Domain
	t := &types.DistributionTenant{Id: aws.String("dt-" + d), DistributionId: in.DistributionId, ConnectionGroupId: in.ConnectionGroupId, Domains: []types.DomainResult{{Domain: aws.String(d)}}, Enabled: aws.Bool(true), Status: aws.String("InProgress")}
	f.tenants[d] = t
	return &cf.CreateDistributionTenantOutput{DistributionTenant: t}, nil
}

func (f *fakeAPI) UpdateDistributionTenant(_ context.Context, in *cf.UpdateDistributionTenantInput, _ ...func(*cf.Options)) (*cf.UpdateDistributionTenantOutput, error) {
	for _, t := range f.tenants {
		if *t.Id == *in.Id {
			t.Enabled = in.Enabled
			t.Customizations = in.Customizations
			if !*in.Enabled {
				f.disabled = append(f.disabled, *in.Id)
			}
			return &cf.UpdateDistributionTenantOutput{DistributionTenant: t, ETag: aws.String("e2")}, nil
		}
	}
	return nil, &types.EntityNotFound{}
}

func (f *fakeAPI) DeleteDistributionTenant(_ context.Context, in *cf.DeleteDistributionTenantInput, _ ...func(*cf.Options)) (*cf.DeleteDistributionTenantOutput, error) {
	for d, t := range f.tenants {
		if *t.Id == *in.Id {
			if *t.Enabled {
				return nil, &types.ResourceNotDisabled{}
			}
			delete(f.tenants, d)
			f.deleted = append(f.deleted, *in.Id)
			return &cf.DeleteDistributionTenantOutput{}, nil
		}
	}
	return nil, &types.EntityNotFound{}
}

func (f *fakeAPI) GetManagedCertificateDetails(_ context.Context, in *cf.GetManagedCertificateDetailsInput, _ ...func(*cf.Options)) (*cf.GetManagedCertificateDetailsOutput, error) {
	return &cf.GetManagedCertificateDetailsOutput{ManagedCertificateDetails: &types.ManagedCertificateDetails{
		CertificateStatus: f.certs[*in.Identifier], CertificateArn: aws.String("arn:cert:" + *in.Identifier)}}, nil
}

func TestProvision_CreatesATenantWithAManagedCertificate(t *testing.T) {
	api := newFake()
	p := New(api, "E123", "cg-1")
	res, err := p.Provision(context.Background(), "shop.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if res.TenantID != "dt-shop.example.com" || len(api.creates) != 1 {
		t.Fatalf("res=%+v creates=%d", res, len(api.creates))
	}
	in := api.creates[0]
	if *in.DistributionId != "E123" || *in.ConnectionGroupId != "cg-1" || *in.Domains[0].Domain != "shop.example.com" ||
		in.ManagedCertificateRequest == nil || in.ManagedCertificateRequest.ValidationTokenHost != types.ValidationTokenHostCloudFront {
		t.Fatalf("create input %+v", in)
	}

	// Verify again: no second tenant.
	if _, err := p.Provision(context.Background(), "shop.example.com"); err != nil || len(api.creates) != 1 {
		t.Fatalf("re-provision created another tenant: %v %d", err, len(api.creates))
	}
}

func TestProvision_ReenablesATenantLeftDisabled(t *testing.T) {
	api := newFake()
	api.tenants["shop.example.com"] = &types.DistributionTenant{Id: aws.String("dt-1"), Enabled: aws.Bool(false), DistributionId: aws.String("E123")}
	p := New(api, "E123", "cg-1")
	if _, err := p.Provision(context.Background(), "shop.example.com"); err != nil {
		t.Fatal(err)
	}
	if !*api.tenants["shop.example.com"].Enabled || len(api.creates) != 0 {
		t.Fatal("expected the existing tenant re-enabled, not a new one")
	}
}

func TestCertStatus_ReadyOnlyWhenIssued(t *testing.T) {
	api := newFake()
	p := New(api, "E123", "cg-1")
	_, _ = p.Provision(context.Background(), "shop.example.com")

	api.certs["dt-shop.example.com"] = types.ManagedCertificateStatusPendingValidation
	if ready, msg, err := p.CertStatus(context.Background(), "shop.example.com"); err != nil || ready || msg == "" {
		t.Fatalf("pending: %v %q %v", ready, msg, err)
	}
	api.certs["dt-shop.example.com"] = types.ManagedCertificateStatusIssued
	if ready, _, err := p.CertStatus(context.Background(), "shop.example.com"); err != nil || !ready {
		t.Fatalf("issued: %v %v", ready, err)
	}
	// CloudFront issues the managed certificate but does not attach it: the
	// tenant serves nothing over HTTPS until it is set as its certificate.
	c := api.tenants["shop.example.com"].Customizations
	if c == nil || c.Certificate == nil || aws.ToString(c.Certificate.Arn) != "arn:cert:dt-shop.example.com" {
		t.Fatalf("issued certificate not attached: %+v", c)
	}
	if !*api.tenants["shop.example.com"].Enabled {
		t.Fatal("attaching the certificate must not disable the tenant")
	}
	api.certs["dt-shop.example.com"] = types.ManagedCertificateStatusValidationTimedOut
	if _, _, err := p.CertStatus(context.Background(), "shop.example.com"); err == nil {
		t.Fatal("a timed-out validation must surface as an error")
	}
}

func TestDeprovision_DisablesThenDeletes_AndIgnoresMissing(t *testing.T) {
	api := newFake()
	p := New(api, "E123", "cg-1")
	_, _ = p.Provision(context.Background(), "shop.example.com")
	if err := p.Deprovision(context.Background(), "shop.example.com"); err != nil {
		t.Fatal(err)
	}
	if len(api.disabled) != 1 || len(api.deleted) != 1 {
		t.Fatalf("disabled=%v deleted=%v", api.disabled, api.deleted)
	}
	if err := p.Deprovision(context.Background(), "gone.example.com"); err != nil {
		t.Fatalf("missing tenant: %v", err)
	}
}

func TestDeprovision_LeavesItDisabledWhenDeleteMustWait(t *testing.T) {
	api := &stuckDelete{fakeAPI: newFake()}
	p := New(api, "E123", "cg-1")
	_, _ = p.Provision(context.Background(), "shop.example.com")
	if err := p.Deprovision(context.Background(), "shop.example.com"); err != nil {
		t.Fatalf("a disabled tenant awaiting deploy is not a failure: %v", err)
	}
	if *api.tenants["shop.example.com"].Enabled {
		t.Fatal("tenant must at least be disabled")
	}
}

type stuckDelete struct{ *fakeAPI }

func (s *stuckDelete) DeleteDistributionTenant(context.Context, *cf.DeleteDistributionTenantInput, ...func(*cf.Options)) (*cf.DeleteDistributionTenantOutput, error) {
	return nil, &types.ResourceInUse{}
}

var _ = errors.New
