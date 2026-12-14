package platformadmin

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/idempotency"
)

// SweepSpec is the cron expression for the idempotency-key sweep — runs at
// 09:45 UTC daily, a free slot alongside the other daily crons (00:15
// expiry, 02:00 audit prune, 09:00 banner, 09:15 SCA, 09:30 trial).
const SweepSpec = "45 9 * * *"

// sweepGrace keeps the idempotency prune strictly behind Lookup's view of
// expiry. Lookup judges replay against the DATABASE clock (store.go); this
// sweep passes an app-clock instant. Without a margin, an app clock running
// ahead of the DB clock could delete a key Lookup would still honour, and a
// retry that should have replayed would silently re-execute the write
// instead. An hour is far beyond any plausible NTP skew and costs only a
// slightly later cleanup of rows that are already unreachable.
const sweepGrace = time.Hour

// SweepExpiredIdempotencyKeys deletes idempotency_keys rows that expired
// more than sweepGrace ago.
func SweepExpiredIdempotencyKeys(ctx context.Context, db *gorm.DB) (int64, error) {
	return idempotency.SweepExpired(ctx, db, time.Now().UTC().Add(-sweepGrace))
}
