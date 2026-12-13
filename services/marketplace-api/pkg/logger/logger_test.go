package logger

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestLoggerRedactsSensitiveAttributes(t *testing.T) {
	for _, env := range []string{"dev", "prod"} {
		t.Run(env, func(t *testing.T) {
			var out bytes.Buffer
			log := newLogger(env, &out)
			log.With("email", "alice@example.test").WithGroup("operation").Error("send failed",
				"display_name", "Alice Example", "filename", "private-person.pdf",
				"phone_number", "+61412345678", "authorization", "Bearer private-credential",
				"err", errors.New("sql failed: alice@example.test password=private-password"),
				"payload", map[string]any{"fullName": "Alice Example"},
				"customer", struct{ Name string }{"Alice Example"},
				"text_body", "123456 is your login code", "request_id", "request-123", "status", 503,
				slog.Group("headers", "Cookie", "private-cookie"))
			got := out.String()
			for _, private := range []string{"alice@example.test", "+61412345678", "private-credential", "private-password", "Alice Example", "private-person.pdf", "123456", "private-cookie"} {
				if strings.Contains(got, private) {
					t.Errorf("%s logger leaked sensitive fixture", env)
				}
			}
			if !strings.Contains(got, "request-123") || !strings.Contains(got, "503") || !strings.Contains(got, "send failed") {
				t.Error("lost operational metadata")
			}
		})
	}
}

func TestLoggerDoesNotTrustCallerSuppliedSourceObjects(t *testing.T) {
	var out bytes.Buffer
	newLogger("prod", &out).Info("event", "source", map[string]any{"name": "private-person"})
	if strings.Contains(out.String(), "private-person") {
		t.Error("reserved source key bypassed redaction")
	}
	if !strings.Contains(out.String(), "logger_test.go") {
		t.Error("lost built-in source location")
	}
}

func TestLoggerRedactsAPIKeyAttributes(t *testing.T) {
	var out bytes.Buffer
	log := newLogger("prod", &out)
	for _, field := range []string{"api_key", "apiKey", "X-Api-Key", "shippit_api_key"} {
		log.Info("connection checked", field, "synthetic-api-key")
	}
	if strings.Contains(out.String(), "synthetic-api-key") {
		t.Error("API key attribute was logged")
	}
}
