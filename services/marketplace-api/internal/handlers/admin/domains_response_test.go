package admin

import (
	"github.com/mark8ly/marketplace-api/internal/domain"
	"testing"
)

func TestDomainResponseShowsCertificateFailure(t *testing.T) {
	message := "Certificate provisioning unavailable"
	h := &DomainsHandler{svc: domain.NewService(domain.ServiceConfig{})}
	response := h.toDomainResponse(domain.CustomDomain{CertError: &message, CFAPITokenRef: "private-reference"})
	if response.Error == nil || *response.Error != message {
		t.Fatal("certificate failure is hidden")
	}
}

func TestManualDomainResponseIncludesCloudFrontOwnershipProof(t *testing.T) {
	h := &DomainsHandler{svc: domain.NewService(domain.ServiceConfig{OwnershipTarget: "d111.cloudfront.net"})}
	response := h.toDomainResponse(domain.CustomDomain{Domain: "example.test", DNSMethod: domain.DNSMethodManual, SSLStatus: domain.SSLStatusPending})
	if response.CloudFrontChallengeHost == nil || *response.CloudFrontChallengeHost != "_cf-challenge.example.test" || response.CloudFrontChallengeValue == nil || *response.CloudFrontChallengeValue != "d111.cloudfront.net" {
		t.Fatal("manual setup is missing certificate ownership proof")
	}
	if response.CloudflareTokenStored {
		t.Fatal("manual setup must not retain a Cloudflare credential")
	}
}
