package notification

import (
	"context"
	"log/slog"

	"github.com/mark8ly/marketplace-api/internal/email"
)

type allowlistSender struct {
	next  Sender
	allow email.RecipientAllowlist
	log   *slog.Logger
}

// WithAllowlist is email.WithAllowlist for platform mail (sign-in codes,
// invites, resets): off-list recipients are dropped on development.
func WithAllowlist(next Sender, allow email.RecipientAllowlist, log *slog.Logger) Sender {
	if len(allow) == 0 {
		return next
	}
	return allowlistSender{next: next, allow: allow, log: log}
}

func (s allowlistSender) Send(ctx context.Context, msg Email) error {
	if !s.allow.Allows(msg.To) {
		s.log.Info("notification: dropped, recipient not on allowlist", "subject", msg.Subject)
		return nil
	}
	return s.next.Send(ctx, msg)
}
