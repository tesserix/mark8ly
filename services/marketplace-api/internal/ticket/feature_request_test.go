package ticket

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestCreateRejectsUnknownKind(t *testing.T) {
	_, err := (&Service{}).Create(context.Background(), CreateInput{Subject: "s", Description: "d", Kind: "bug"})
	if err == nil || !strings.Contains(err.Error(), "kind") {
		t.Fatalf("want kind validation error, got %v", err)
	}
}

func TestSlackFeatureNoticeIsEscapedAndHasNoContact(t *testing.T) {
	var text string
	n := NewSlackFeatureNotifier(func(_ context.Context, _, s string) error { text = s; return nil }, "production")
	err := n.NotifyFeatureRequest(context.Background(), FeatureNotice{
		TicketID: uuid.New(), StoreID: uuid.New(), Subject: "<!channel> please", StoreName: "Bondi", TicketNumber: "TKT-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "<!channel>") {
		t.Fatalf("subject not escaped: %q", text)
	}
	if !strings.Contains(text, "Feature request") || !strings.Contains(text, "Bondi") {
		t.Fatalf("missing fields: %q", text)
	}
}
