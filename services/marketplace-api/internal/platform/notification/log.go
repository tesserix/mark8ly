package notification

import (
	"context"
	"log/slog"
)

// LogSender records delivery metadata without message content, even in development.
type LogSender struct {
	log *slog.Logger
}

// NewLogSender constructs a LogSender that writes to the given logger.
func NewLogSender(log *slog.Logger) *LogSender {
	return &LogSender{log: log}
}

// Send validates the message and records only its size.
func (l *LogSender) Send(ctx context.Context, msg Email) error {
	if err := validate(msg); err != nil {
		return err
	}
	l.log.InfoContext(ctx, "notification (log-only)",
		slog.Int("html_bytes", len(msg.HTMLBody)),
		slog.Int("text_bytes", len(msg.TextBody)),
	)
	return nil
}

// Name identifies the log-only transport in fallback-chain logs.
func (l *LogSender) Name() string { return "log" }
