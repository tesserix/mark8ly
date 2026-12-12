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
