package email

import (
	"context"
	"log/slog"
	"strings"
)

// RecipientAllowlist is the development guard that replaces the SES
// sandbox: development carries a copy of prod data, so its mail may only
// reach the addresses in EMAIL_RECIPIENT_ALLOWLIST (comma-separated).
// Empty means no guard (production).
type RecipientAllowlist map[string]bool

// ParseAllowlist reads the comma-separated list; blank entries are ignored.
func ParseAllowlist(raw string) RecipientAllowlist {
	l := RecipientAllowlist{}
	for _, a := range strings.Split(raw, ",") {
		if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
			l[a] = true
		}
	}
	return l
}

// Allows reports whether mail to addr may be sent. An empty list allows all.
func (l RecipientAllowlist) Allows(addr string) bool {
	return len(l) == 0 || l[strings.ToLower(strings.TrimSpace(addr))]
}

type allowlistSender struct {
	next  Sender
	allow RecipientAllowlist
	log   *slog.Logger
}

// WithAllowlist wraps next so mail to anyone off the list is dropped
// (logged, not an error, so flows behave as if it was sent).
func WithAllowlist(next Sender, allow RecipientAllowlist, log *slog.Logger) Sender {
	if len(allow) == 0 {
		return next
	}
	log.Info("email: recipient allowlist active", "size", len(allow))
	return allowlistSender{next: next, allow: allow, log: log}
}

func (s allowlistSender) Send(ctx context.Context, msg Message) error {
	if !s.allow.Allows(msg.To) {
		s.log.Info("email: dropped, recipient not on allowlist", "subject", msg.Subject)
		return nil
	}
	return s.next.Send(ctx, msg)
}
