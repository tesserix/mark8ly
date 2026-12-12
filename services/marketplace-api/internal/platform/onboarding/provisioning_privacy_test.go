package onboarding

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"
)

func TestProvisioningFailureOmitsEmailAndProviderPayload(t *testing.T) {
	var out bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(previous) })
	err := provisioningError(errors.New("private-provider-response alice@example.test"), "session-123", "alice@example.test", "private-password")
	if err == nil {
		t.Fatal("failure was swallowed")
	}
	for _, value := range []string{"alice@example.test", "private-provider-response", "private-password"} {
		if strings.Contains(out.String(), value) {
			t.Error("provisioning diagnostic disclosed personal data")
		}
	}
	if !strings.Contains(out.String(), "session-123") {
		t.Error("missing correlation identifier")
	}
}
