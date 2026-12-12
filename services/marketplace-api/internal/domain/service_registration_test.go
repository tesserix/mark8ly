package domain

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type registrationCF struct {
	addCalls  int
	addErr    error
	seenToken string
}

func (f *registrationCF) AddDomain(ctx context.Context, name, token string) (string, string, error) {
	f.addCalls++
	f.seenToken = token
	return "zone-fixture", "record-fixture", f.addErr
}
func (f *registrationCF) RemoveDomain(context.Context, string, string, string) error { return nil }
func (f *registrationCF) VerifyDomain(context.Context, string, string, string) (bool, bool, error) {
	return true, false, nil
}

func TestVerifyRecoversUnfinishedCloudflareRegistration(t *testing.T) {
	d := newTestDomain(DomainStatusPending, SSLStatusPending)
	d.DNSMethod = DNSMethodCloudflare
	d.CFAPITokenRef = "synthetic-token"
	repo := newMemRepo(d)
	cf := &registrationCF{}
	svc := NewService(ServiceConfig{Repo: repo, CF: cf, Logger: newSilentLogger()})
	out, err := svc.Verify(t.Context(), d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != DomainStatusActive || out.CloudflareZoneID == nil || *out.CloudflareZoneID != "zone-fixture" || cf.addCalls != 1 || cf.seenToken != "synthetic-token" {
		t.Fatalf("registration did not recover: status=%s calls=%d", out.Status, cf.addCalls)
	}
	stored, err := repo.GetByID(t.Context(), nil, d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Domain != d.Domain || stored.TenantID != d.TenantID || stored.CFAPITokenRef != d.CFAPITokenRef || stored.CloudflareDNSRecordID == nil {
		t.Fatal("registration lost stored domain context")
	}
	if _, err := svc.Verify(t.Context(), d.StoreID, d.ID); err != nil {
		t.Fatal(err)
	}
	if cf.addCalls != 1 {
		t.Fatal("registered an already registered domain again")
	}
}

func TestFailedCloudflareRecoveryPreservesDomainAndReportsActualFailure(t *testing.T) {
	d := newTestDomain(DomainStatusPending, SSLStatusPending)
	d.DNSMethod = DNSMethodCloudflare
	d.CFAPITokenRef = "synthetic-token"
	repo := newMemRepo(d)
	cf := &registrationCF{addErr: errors.New("Cloudflare token cannot access the requested zone")}
	svc := NewService(ServiceConfig{Repo: repo, CF: cf, Logger: newSilentLogger()})
	out, err := svc.Verify(t.Context(), d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != DomainStatusError || out.ErrorMessage == nil || *out.ErrorMessage != cf.addErr.Error() {
		t.Fatalf("wrong registration outcome: %s", out.Status)
	}
	stored, err := repo.GetByID(t.Context(), nil, d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Domain != d.Domain || stored.TenantID != d.TenantID || stored.CFAPITokenRef != d.CFAPITokenRef {
		t.Fatal("failed registration destroyed the domain context")
	}
}

type registrationRepo struct{ *memRepo }

func (r *registrationRepo) Create(_ context.Context, _ *gorm.DB, d *CustomDomain) error {
	d.ID = uuid.New()
	r.mu.Lock()
	defer r.mu.Unlock()
	copy := *d
	r.rows[d.ID] = &copy
	return nil
}

type registrationResolver struct{}

func (registrationResolver) LookupNS(context.Context, string) ([]*net.NS, error) {
	return []*net.NS{{Host: "ns.example.test."}}, nil
}

type registrationSecrets struct{}

func (registrationSecrets) Put(context.Context, SecretScope, string) (string, error) {
	return "opaque-saved-reference", nil
}
func (registrationSecrets) Get(_ context.Context, ref string) (string, error) {
	if ref != "opaque-saved-reference" {
		return "", errors.New("unexpected secret reference")
	}
	return "synthetic-token", nil
}
func (registrationSecrets) Destroy(context.Context, string) error { return nil }

func TestAddCompletesCloudflareRegistrationBeforeReturning(t *testing.T) {
	repo := &registrationRepo{newMemRepo(nil)}
	cf := &registrationCF{}
	svc := NewService(ServiceConfig{Repo: repo, CF: cf, Secrets: registrationSecrets{}, Resolver: registrationResolver{}, Logger: newSilentLogger()})
	out, err := svc.Add(t.Context(), AddInput{TenantID: uuid.New(), StoreID: uuid.New(), StoreSlug: "demo", Domain: "merchant-example.com", DNSMethod: DNSMethodCloudflare, CFAPIToken: "synthetic-token"})
	if err != nil {
		t.Fatal(err)
	}
	if out.CloudflareZoneID == nil || out.CloudflareDNSRecordID == nil || out.Status != DomainStatusVerifying {
		t.Fatal("returned before registration was persisted")
	}
	if out.CFAPITokenRef != "opaque-saved-reference" || cf.seenToken != "synthetic-token" || cf.addCalls != 1 {
		t.Fatal("incorrect scoped credential handling")
	}
}

type registrationProvisioner struct {
	calls int
	ready bool
	err   error
}

func (p *registrationProvisioner) Provision(context.Context, string) (*ProvisionResult, error) {
	p.calls++
	return &ProvisionResult{CertSecretName: "tenant-fixture"}, p.err
}
func (p *registrationProvisioner) Deprovision(context.Context, string) error { return nil }
func (p *registrationProvisioner) CertStatus(context.Context, string) (bool, string, error) {
	return p.ready, "Certificate is being issued", p.err
}
func TestCloudflareSSLRefreshRecoversProvisioningAndPersistsReady(t *testing.T) {
	d := newTestDomain(DomainStatusActive, SSLStatusPending)
	d.DNSMethod = DNSMethodCloudflare
	p := &registrationProvisioner{ready: true}
	svc := NewService(ServiceConfig{Repo: newMemRepo(d), Provisioner: p, Logger: newSilentLogger()})
	out, err := svc.RefreshCertStatus(t.Context(), d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.calls != 1 || out.SSLStatus != SSLStatusActive || out.CertStatus != "ready" || out.CertSecretName == nil {
		t.Fatalf("SSL refresh did not recover: calls=%d ssl=%s cert=%s", p.calls, out.SSLStatus, out.CertStatus)
	}
}
func TestSSLRefreshPersistsProvisioningFailure(t *testing.T) {
	d := newTestDomain(DomainStatusActive, SSLStatusPending)
	d.DNSMethod = DNSMethodCloudflare
	p := &registrationProvisioner{err: errors.New("certificate service unavailable")}
	svc := NewService(ServiceConfig{Repo: newMemRepo(d), Provisioner: p, Logger: newSilentLogger()})
	out, err := svc.RefreshCertStatus(t.Context(), d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.CertStatus != "failed" || out.CertError == nil || *out.CertError != p.err.Error() || out.SSLStatus == SSLStatusActive {
		t.Fatal("certificate failure was hidden")
	}
}

type disposableSecrets struct {
	registrationSecrets
	destroyed  string
	destroyErr error
}

func (s *disposableSecrets) Destroy(_ context.Context, ref string) error {
	s.destroyed = ref
	return s.destroyErr
}

func TestSSLReadyDiscardsCloudflareCredentialButPendingRetainsIt(t *testing.T) {
	d := newTestDomain(DomainStatusActive, SSLStatusPending)
	d.DNSMethod = DNSMethodCloudflare
	d.CFAPITokenRef = "opaque-saved-reference"
	cert := "tenant-fixture"
	d.CertSecretName = &cert
	repo := newMemRepo(d)
	secrets := &disposableSecrets{}
	p := &registrationProvisioner{}
	svc := NewService(ServiceConfig{Repo: repo, Provisioner: p, Secrets: secrets, Logger: newSilentLogger()})
	out, err := svc.RefreshCertStatus(t.Context(), d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.CFAPITokenRef == "" || secrets.destroyed != "" {
		t.Fatal("removed credential before TLS was ready")
	}
	p.ready = true
	out, err = svc.RefreshCertStatus(t.Context(), d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := repo.GetByID(t.Context(), nil, d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.CFAPITokenRef != "" || stored.CFAPITokenRef != "" || secrets.destroyed != "opaque-saved-reference" {
		t.Fatal("retained Cloudflare credential after successful verification")
	}
}

type setupRepo struct{ *memRepo }

func (r *setupRepo) ListNeedingSetup(_ context.Context, _ *gorm.DB, _ string, limit int) ([]CustomDomain, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []CustomDomain{}
	for _, d := range r.rows {
		if len(out) < limit {
			out = append(out, *d)
		}
	}
	return out, nil
}
func TestReconcileCompletesDomainWithoutBrowserRefresh(t *testing.T) {
	d := newTestDomain(DomainStatusPending, SSLStatusPending)
	d.DNSMethod = DNSMethodCloudflare
	d.CFAPITokenRef = "opaque-saved-reference"
	repo := &setupRepo{newMemRepo(d)}
	secrets := &disposableSecrets{}
	svc := NewService(ServiceConfig{Repo: repo, CF: &registrationCF{}, Provisioner: &registrationProvisioner{ready: true}, Secrets: secrets, Logger: newSilentLogger()})
	if err := svc.ReconcilePending(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	stored, err := repo.GetByID(t.Context(), nil, d.StoreID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != DomainStatusActive || stored.SSLStatus != SSLStatusActive || stored.CFAPITokenRef != "" {
		t.Fatal("automatic setup did not complete and discard credential")
	}
}
