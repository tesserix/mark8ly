package server

import (
	"encoding/json"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/platform/pkg/config"
)

func TestOnboardingChatDisabledKeepsEventRetryable(t *testing.T) {
	handler, err := onboardingChatHandler(&config.Config{})
	if err != nil || handler == nil {
		t.Fatalf("disabled feature must still register a retryable handler: %v", err)
	}
	if err := handler(t.Context(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("disabled replica acknowledged an undelivered event")
	}
}

func TestSlackDeliversBothNoticesWhenEnabled(t *testing.T) {
	cfg := &config.Config{
		SlackNoticesEnabled: true, SlackWebhookURL: "https://hooks.slack.com/services/T/B/x",
	}
	if h, err := onboardingChatHandler(cfg); err != nil || h == nil {
		t.Fatalf("signup handler: %v", err)
	}
	if h, err := deletedNoticeHandler(cfg); err != nil || h == nil {
		t.Fatalf("deleted handler: %v", err)
	}
}

func TestSlackEnabledRequiresAWebhook(t *testing.T) {
	cfg := &config.Config{SlackNoticesEnabled: true}
	if _, err := onboardingChatHandler(cfg); err == nil {
		t.Fatal("signup handler accepted a missing webhook")
	}
	if _, err := deletedNoticeHandler(cfg); err == nil {
		t.Fatal("deleted handler accepted a missing webhook")
	}
}
