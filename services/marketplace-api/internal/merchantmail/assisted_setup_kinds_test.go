package merchantmail

import (
	"testing"

	"github.com/mark8ly/marketplace-api/internal/aisetup"
	"github.com/mark8ly/marketplace-api/internal/email"
)

func TestAISetupMailKinds(t *testing.T) {
	for kind, want := range map[string]email.TemplateID{
		aisetup.MailReadyToCheck: email.TemplateAISetupReadyToCheck,
		aisetup.MailSetupDone:    email.TemplateAISetupDone,
		aisetup.MailSetupLink:    email.TemplateAISetupLink,
	} {
		if got := assistedTemplates[kind]; got != want {
			t.Errorf("kind %q maps to %q, want %q", kind, got, want)
		}
	}
}
