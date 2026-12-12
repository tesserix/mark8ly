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
