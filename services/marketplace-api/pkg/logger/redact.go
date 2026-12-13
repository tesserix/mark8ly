package logger

import (
	"fmt"
	"log/slog"
	"strings"
	"unicode"
)

const redacted = "[REDACTED]"

// Error text and arbitrary objects can embed provider responses, SQL values and personal data.
// Keep structured operational scalars; omit sensitive values before serialization.
func redactAttr(groups []string, a slog.Attr) slog.Attr {
	if a.Key == slog.SourceKey && len(groups) == 0 {
		if _, builtin := a.Value.Any().(*slog.Source); builtin {
			return a
		}
	}
	if err, ok := a.Value.Any().(error); ok {
		return slog.Group(a.Key, slog.String("type", fmt.Sprintf("%T", err)))
	}
	if sensitiveKey(a.Key) {
		return slog.String(a.Key, redacted)
	}
	for _, group := range groups {
		if sensitiveKey(group) {
			return slog.String(a.Key, redacted)
		}
	}
	if a.Value.Kind() == slog.KindAny {
		return slog.String(a.Key, redacted)
	}
	return a
}

func sensitiveKey(key string) bool {
	key = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, key)
	for _, part := range []string{"apikey", "email", "phone", "name", "password", "secret", "token", "cookie", "authorization", "credential", "address", "passport", "birth", "taxid", "nationalid", "aadhaar", "ssn", "cvv", "cardnumber", "accountnumber", "textbody", "htmlbody", "payload"} {
		if strings.Contains(key, part) {
			return true
		}
	}
	switch key {
	case "to", "from", "name", "firstname", "lastname", "fullname", "businessname", "customername", "storename", "description", "reason", "customer", "recipient", "subject", "body", "data", "headers", "request", "response", "code", "otp", "pin", "dob", "ip", "clientip", "useragent", "err", "error", "detail", "details", "cause", "url", "query", "sql", "customargs", "value", "claims":
		return true
	}
	return false
}
