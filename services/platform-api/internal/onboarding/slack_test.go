package onboarding

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestSlackSignupLeavesOutOwnerNameAndEmail(t *testing.T) {
	var got string
	h := NewSlackSignupHandler(func(_ context.Context, msgID, text string) error {
		if msgID != "mark8ly-onboarding-t-1" {
			t.Errorf("msgID = %q", msgID)
		}
		got = text
		return nil
	})
	payload, _ := json.Marshal(signupNotification{
		TenantID: "t-1", StoreID: "s-1", OwnerName: "Jane Owner", OwnerEmail: "jane@example.com",
		BusinessName: "Bondi *Store*", Slug: "bondi", Country: "AU", Classification: "real",
		AdminURL: "https://bondi-admin.mark8ly.com", StorefrontURL: "https://evil.example",
	})
	if err := h(t.Context(), payload); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"New mark8ly signup", "bondi", "AU", "real", "t-1", "<https://bondi-admin.mark8ly.com|Admin>"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, bad := range []string{"Jane", "jane@example.com", "evil.example", "*Store*"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q leaked into %q", bad, got)
		}
	}
}

func TestSlackSignupRejectsIncompleteEvents(t *testing.T) {
	h := NewSlackSignupHandler(func(context.Context, string, string) error { return nil })
	if err := h(t.Context(), json.RawMessage(`{"tenant_id":"t-1"}`)); err == nil {
		t.Fatal("accepted an event without a store")
	}
}
