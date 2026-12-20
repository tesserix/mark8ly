package lifecycle

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/statemachine"
)

// CloseSpec is the cron expression for the 180-day store closure cron: 01:30 UTC daily.
const CloseSpec = "30 1 * * *"

// storeClosedGrace is how long an expired store stays read-only, able to sign in
// and pay, before it is marked closed.
const storeClosedGrace = 180 * 24 * time.Hour

// CloseCron transitions expired → store_closed for subscriptions that have been
// expired for at least 180 days.
// Idempotent: ErrCASConflict and ErrInvalidTransition are swallowed.
type CloseCron struct {
	db      *gorm.DB
	emitter *audit.Emitter
	logger  *slog.Logger
	clock   func() time.Time
}

// NewCloseCron constructs a CloseCron.
func NewCloseCron(db *gorm.DB, emitter *audit.Emitter, logger *slog.Logger, clock func() time.Time) *CloseCron {
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &CloseCron{db: db, emitter: emitter, logger: logger, clock: clock}
}

// Run selects expired rows whose updated_at (i.e. the time they entered the
// expired state) is older than 180 days and transitions each to store_closed.
func (c *CloseCron) Run(ctx context.Context) error {
	cutoff := c.clock().UTC().Add(-storeClosedGrace)
	var rows []subscription.StoreSubscription
	err := c.db.WithContext(ctx).
		Where("status = ?", subscription.StatusExpired).
		Where("updated_at <= ?", cutoff).
		Find(&rows).Error
	if err != nil {
		return err
	}
	c.logger.Info("lifecycle: close cron started", "eligible", len(rows), "cutoff", cutoff)
	for i := range rows {
		c.closeOne(ctx, &rows[i])
	}
	return nil
}

func (c *CloseCron) closeOne(ctx context.Context, row *subscription.StoreSubscription) {
	err := statemachine.Transition(ctx, statemachine.TransitionInput{
		DB:       c.db,
		Emitter:  c.emitter,
		TenantID: row.TenantID,
		StoreID:  row.StoreID,
		From:     subscription.StatusExpired,
		To:       subscription.StatusStoreClosed,
		Actor:    "system:cron:lifecycle_close",
		Reason:   "lifecycle:expired_180d",
	})
	switch {
	case err == nil:
		c.logger.Info("lifecycle: store closed (180d post-expiry)",
			"store_id", row.StoreID, "tenant_id", row.TenantID)
	case errors.Is(err, statemachine.ErrCASConflict):
		// Another writer moved it — skip.
	case errors.Is(err, statemachine.ErrInvalidTransition):
		// Already closed — skip.
	default:
		c.logger.Error("lifecycle: close transition failed",
			"store_id", row.StoreID, "err", err)
	}
}
