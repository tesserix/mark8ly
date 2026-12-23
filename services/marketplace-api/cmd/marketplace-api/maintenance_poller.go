package main

import (
	"context"
	"log/slog"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/maintenance"
	"github.com/mark8ly/marketplace-api/pkg/config"
)

// startMaintenancePoller runs the one maintenance poller (#1576). Call it only
// where RUN_WORKERS is true: in production that is the backend task, whose
// role platform-api grants read-maintenance. Unconfigured, maintenance mode
// stays off and nothing is started.
func startMaintenancePoller(ctx context.Context, cfg *config.Config, db *gorm.DB, log *slog.Logger) bool {
	if cfg.MaintenanceURL == "" {
		log.Info("maintenance: poller disabled (no MAINTENANCE_URL); maintenance mode is off")
		return false
	}
	tr, err := consoleTransport(ctx)
	if err != nil {
		log.Error("maintenance: poller disabled (AWS config unavailable); maintenance mode is off", "error", err)
		return false
	}
	go maintenance.NewPoller(cfg.MaintenanceURL, tr, db, log).Run(ctx, maintenance.PollInterval)
	log.Info("maintenance: poller started", "interval", maintenance.PollInterval.String())
	return true
}
