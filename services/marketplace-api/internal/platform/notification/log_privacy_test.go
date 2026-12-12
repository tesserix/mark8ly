package notification

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestLogSenderDoesNotRecordRecipientOrMessage(t *testing.T) {
	var out bytes.Buffer
	sender := NewLogSender(slog.New(slog.NewJSONHandler(&out, nil)))
	err := sender.Send(context.Background(), Email{To: "alice@example.test", From: "private-sender@example.test", Subject: "123456 is your code", HTMLBody: "private-html", TextBody: "private-body"})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"alice@example.test", "private-sender", "123456", "private-html", "private-body"} {
		if strings.Contains(out.String(), value) {
			t.Error("notification diagnostic leaked message content")
		}
	}
	if !strings.Contains(out.String(), "notification (log-only)") {
		t.Error("missing delivery diagnostic")
	}
}
