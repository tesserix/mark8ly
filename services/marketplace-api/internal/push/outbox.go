package push

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Merchant push on AWS. OutboxPublisher queues a row per notification in the
// same database the notification is written to, and OutboxWorker (run by the
// Backend task, RUN_WORKERS=true) delivers queued rows to the store's admin
// devices. Replaces the GCP Pub/Sub topic + OIDC push subscription: no new
// infrastructure, and a Lambda request never waits on the Expo API.

const (
	outboxBatch       = 50
	outboxMaxAttempts = 5
	// A row claimed longer ago than this is assumed abandoned by a worker
	// that died mid-send and is claimed again.
	outboxReclaimAfter = 2 * time.Minute
	outboxKeepSent     = 7 * 24 * time.Hour
)

// OutboxPublisher implements notification.PushPublisher.
type OutboxPublisher struct {
	db     *gorm.DB
	logger *slog.Logger
}

func NewOutboxPublisher(db *gorm.DB, logger *slog.Logger) *OutboxPublisher {
	if logger == nil {
		logger = slog.Default()
	}
	return &OutboxPublisher{db: db, logger: logger}
}

// EnqueuePush joins the business transaction. Reusing the inbox UUID
// makes a repeated enqueue of that notification idempotent.
func (p *OutboxPublisher) EnqueuePush(ctx context.Context, tx *gorm.DB, id, storeID uuid.UUID, kind, title, body, link string) error {
	return tx.WithContext(ctx).Exec(
		`INSERT INTO merchant_push_outbox (id,store_id,type,title,body,deep_link)
 VALUES (?,?,?,?,?,?) ON CONFLICT (id) DO NOTHING`, id, storeID, kind, title, body, link).Error
}

// PublishPush queues one push. Errors are logged, never returned: a failed
// push must not fail the write that triggered it.
func (p *OutboxPublisher) PublishPush(ctx context.Context, storeID uuid.UUID, notifType, title, body, deepLink string) {
	if p == nil || p.db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	err := p.EnqueuePush(ctx, p.db, uuid.New(), storeID, notifType, title, body, deepLink)
	if err != nil {
		p.logger.Error("merchant push queue failed", "store_id", storeID.String(), "type", notifType, "err", err)
	}
}

// TokenStore is the slice of Repository delivery needs.
type TokenStore interface {
	ListByStore(storeID uuid.UUID) ([]Token, error)
	DeleteByToken(tokenStr string) error
}

// PushSender is the slice of Sender delivery needs.
type PushSender interface {
	Send(tokens []string, title, body, deepLink string) (*SendResult, error)
}

// Deliver sends one push to every admin device of a store and prunes tokens
// Expo reports as gone. Shared by the Pub/Sub handler and the outbox worker.
func Deliver(repo TokenStore, sender PushSender, storeID uuid.UUID, title, body, deepLink string) (sent, stale int, err error) {
	tokens, err := repo.ListByStore(storeID)
	if err != nil {
		return 0, 0, err
	}
	if len(tokens) == 0 {
		return 0, 0, nil
	}
	strs := make([]string, len(tokens))
	for i, t := range tokens {
		strs[i] = t.TokenStr
	}
	result, err := sender.Send(strs, title, body, deepLink)
	if err != nil {
		return 0, 0, err
	}
	var delErr error
	for _, s := range result.StaleTokens {
		delErr = errors.Join(delErr, repo.DeleteByToken(s))
	}
	return len(strs), len(result.StaleTokens), delErr
}

type outboxRow struct {
	ID       uuid.UUID
	StoreID  uuid.UUID
	Type     string
	Title    string
	Body     string
	DeepLink string
	Attempts int
}

// OutboxWorker delivers queued merchant pushes.
type OutboxWorker struct {
	db     *gorm.DB
	repo   TokenStore
	sender PushSender
	logger *slog.Logger
}

func NewOutboxWorker(db *gorm.DB, repo TokenStore, sender PushSender, logger *slog.Logger) *OutboxWorker {
	if logger == nil {
		logger = slog.Default()
	}
	return &OutboxWorker{db: db, repo: repo, sender: sender, logger: logger}
}

// Start polls every interval until ctx ends; the channel closes on exit.
func (w *OutboxWorker) Start(ctx context.Context, interval time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			if _, err := w.RunOnce(ctx); err != nil && ctx.Err() == nil {
				w.logger.Error("merchant push worker tick failed", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return done
}

// RunOnce claims and delivers one batch, and returns how many it delivered.
func (w *OutboxWorker) RunOnce(ctx context.Context) (int, error) {
	db := w.db.WithContext(ctx)
	var rows []outboxRow
	err := db.Raw(`
		UPDATE merchant_push_outbox SET attempts = attempts + 1, claimed_at = now()
		WHERE id IN (
			SELECT id FROM merchant_push_outbox
			WHERE sent_at IS NULL AND attempts < ?
			  AND (claimed_at IS NULL OR claimed_at < now() - make_interval(secs => ?))
			ORDER BY created_at
			LIMIT ?
			FOR UPDATE SKIP LOCKED)
		RETURNING id, store_id, type, title, body, deep_link, attempts`,
		outboxMaxAttempts, outboxReclaimAfter.Seconds(), outboxBatch).Scan(&rows).Error
	if err != nil {
		return 0, err
	}
	delivered := 0
	for _, r := range rows {
		sent, stale, derr := Deliver(w.repo, w.sender, r.StoreID, r.Title, r.Body, r.DeepLink)
		if derr != nil && sent == 0 {
			w.logger.Warn("merchant push delivery failed", "store_id", r.StoreID, "type", r.Type, "attempt", r.Attempts)
			if err := db.Exec(`UPDATE merchant_push_outbox SET last_error = 'delivery_failed', claimed_at = NULL WHERE id = ? AND attempts = ? AND sent_at IS NULL`,
				r.ID, r.Attempts).Error; err != nil {
				return delivered, err
			}
			continue
		}
		if err := db.Exec(`UPDATE merchant_push_outbox SET sent_at = now(), last_error = '' WHERE id = ? AND attempts = ? AND sent_at IS NULL`, r.ID, r.Attempts).Error; err != nil {
			return delivered, err
		}
		delivered++
		w.logger.Info("merchant push delivered", "store_id", r.StoreID, "type", r.Type, "sent", sent, "stale_removed", stale)
	}
	// Keep the table small: delivered rows go after a week, and rows that
	// ran out of attempts go a week after they were queued.
	if err := db.Exec(`DELETE FROM merchant_push_outbox
		WHERE (sent_at IS NOT NULL AND sent_at < now() - make_interval(secs => ?))
		   OR (sent_at IS NULL AND attempts >= ? AND created_at < now() - make_interval(secs => ?))`,
		outboxKeepSent.Seconds(), outboxMaxAttempts, outboxKeepSent.Seconds()).Error; err != nil {
		return delivered, err
	}
	return delivered, nil
}
