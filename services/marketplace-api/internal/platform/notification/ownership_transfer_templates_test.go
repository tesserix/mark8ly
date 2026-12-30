package notification

import (
	"strings"
	"testing"
)

func TestOwnershipTransferTemplates_RenderAndAreRegistered(t *testing.T) {
	vars := OwnershipTransferVars{
		StoreName: "Bondi", FromEmail: "old@example.com", ToEmail: "new@example.com",
		Code: "123456", AcceptURL: "https://admin.example.com/accept-transfer?token=t", ExpiresOn: "7 January 2027",
		SupportEmail: "help@example.com",
	}
	registered := strings.Join(RegisteredKeys(), ",")
	for key, want := range map[string]string{
		"ownership_transfer_code":      "123456",
		"ownership_transfer_invite":    "accept-transfer?token=t",
		"ownership_transfer_cancelled": "was cancelled",
		"ownership_transfer_done":      "is now an admin",
	} {
		if !strings.Contains(registered, key) {
			t.Errorf("%s is not registered", key)
		}
		msg, err := RenderEmbedded(key, "to@example.com", "from@example.com", "tid", vars)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		if msg.Subject == "" || !strings.Contains(msg.TextBody, want) || !strings.Contains(msg.HTMLBody, want) ||
			!strings.Contains(msg.TextBody, "help@example.com") || strings.Contains(msg.HTMLBody, "{{") {
			t.Errorf("%s rendered badly: subject=%q", key, msg.Subject)
		}
	}
}
