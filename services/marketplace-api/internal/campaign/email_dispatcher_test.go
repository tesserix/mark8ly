package campaign

import (
	"context"
	"log/slog"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/email"
)

type captureSender struct{ got email.Message }

func (c *captureSender) Send(_ context.Context, m email.Message) error { c.got = m; return nil }

func dispatchOne(t *testing.T, d *EmailDispatcher) {
	t.Helper()
	err := d.Send(context.Background(), OutboundEmail{
		Recipient: "shopper@example.com", Subject: "Sale", TextBody: "hi",
		StoreID: "6f1c2b9e-0000-4000-8000-000000000001",
		Sender:  email.StoreSender{Name: "Leaf Shop", Slug: "leaf-shop", ContactEmail: "owner@example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEmailDispatcherCampaignDomain(t *testing.T) {
	s := &captureSender{}
	dispatchOne(t, NewEmailDispatcher(s, "noreply@dev.mark8ly.com", slog.Default()).
		WithCampaignDomain("news@news-dev.getmark8ly.com", "campaign-set"))
	m := s.got
	if m.From != "leaf-shop@news-dev.getmark8ly.com" || m.ReplyTo != "owner@example.com" {
		t.Fatalf("from=%q reply-to=%q", m.From, m.ReplyTo)
	}
	if m.ConfigurationSet != "campaign-set" || !m.NoFallback {
		t.Fatalf("config set=%q no-fallback=%v", m.ConfigurationSet, m.NoFallback)
	}
	if m.CustomArgs["kind"] != "campaign" || m.CustomArgs["store_id"] == "" {
		t.Fatalf("attribution: %v", m.CustomArgs)
	}
}

func TestEmailDispatcherWithoutCampaignDomainIsUnchanged(t *testing.T) {
	s := &captureSender{}
	dispatchOne(t, NewEmailDispatcher(s, "noreply@dev.mark8ly.com", slog.Default()).WithCampaignDomain("", ""))
	m := s.got
	if m.From != "leaf-shop@dev.mark8ly.com" || m.ConfigurationSet != "" || m.NoFallback {
		t.Fatalf("from=%q config set=%q no-fallback=%v", m.From, m.ConfigurationSet, m.NoFallback)
	}
}
