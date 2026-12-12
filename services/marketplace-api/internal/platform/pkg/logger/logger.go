// Package logger provides the shared privacy-safe application logger.
package logger

import (
	"log/slog"

	shared "github.com/mark8ly/marketplace-api/pkg/logger"
)

// New returns the application logger with the same redaction policy in every environment.
func New(env string) *slog.Logger { return shared.New(env) }
