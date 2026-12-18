package push

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// Skipped when TEST_DATABASE_URL is unset.

func TestOutbox_QueueDeliverAndRetry(t *testing.T) {
	db := testdb.NewTx(t)
	ctx := context.Background()
	storeOK, storeDown := uuid.New(), uuid.New()

	pub := NewOutboxPublisher(db, nil)
	pub.PublishPush(ctx, storeOK, "order_created", "New order", "#1001", "/orders/1")
	pub.PublishPush(ctx, storeDown, "order_created", "New order", "#1002", "/orders/2")

	repo := &storeTokens{byStore: map[uuid.UUID][]Token{
		storeOK:   {{TokenStr: "ok"}},
		storeDown: {{TokenStr: "down"}},
	}}
	sender := &failFor{token: "down"}
	w := NewOutboxWorker(db, repo, sender, nil)

	n, err := w.RunOnce(ctx)
	if err != nil || n != 1 {
		t.Fatalf("first run delivered=%d err=%v", n, err)
	}

	var rows []struct {
		StoreID   uuid.UUID
		Attempts  int
		Sent      bool
		Claimed   bool
		LastError string
	}
	if err := db.Raw(`SELECT store_id, attempts, sent_at IS NOT NULL AS sent,
		claimed_at IS NOT NULL AS claimed, last_error FROM merchant_push_outbox`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	for _, r := range rows {
		switch r.StoreID {
		case storeOK:
			if !r.Sent || r.Attempts != 1 {
				t.Errorf("ok row = %+v", r)
			}
		case storeDown:
			if r.Sent || r.Claimed || r.Attempts != 1 || r.LastError == "" {
				t.Errorf("failed row = %+v", r)
			}
		}
	}

	// The failed row is retried; the delivered one is not sent again.
	sender.token = ""
	n, err = w.RunOnce(ctx)
	if err != nil || n != 1 {
		t.Fatalf("second run delivered=%d err=%v", n, err)
	}
	if got := sender.sent["ok"]; got != 1 {
		t.Errorf("ok device got %d pushes, want 1", got)
	}
	if got := sender.sent["down"]; got != 1 {
		t.Errorf("retried device got %d pushes, want 1", got)
	}
}

type storeTokens struct{ byStore map[uuid.UUID][]Token }

func (s *storeTokens) ListByStore(id uuid.UUID) ([]Token, error) { return s.byStore[id], nil }
func (s *storeTokens) DeleteByToken(string) error                { return nil }

type failFor struct {
	token string
	sent  map[string]int
}

func (f *failFor) Send(tokens []string, _, _, _ string) (*SendResult, error) {
	if f.sent == nil {
		f.sent = map[string]int{}
	}
	for _, t := range tokens {
		if t == f.token {
			return nil, context.DeadlineExceeded
		}
	}
	for _, t := range tokens {
		f.sent[t]++
	}
	return &SendResult{}, nil
}

func TestOutbox_RepeatedNotificationAndAbandonedClaim(t *testing.T) {
	db := testdb.NewTx(t)
	ctx := t.Context()
	store, id := uuid.New(), uuid.New()
	publisher := NewOutboxPublisher(db, nil)
	for range 2 {
		if err := publisher.EnqueuePush(ctx, db, id, store, "system_alert", "Stripe settings saved", "Active", ""); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate a worker dying after claiming the row but before delivery.
	if err := db.Exec("UPDATE merchant_push_outbox SET attempts=1,claimed_at=now() WHERE id=?", id).Error; err != nil {
		t.Fatal(err)
	}
	sender := &failFor{}
	worker := NewOutboxWorker(db, &storeTokens{byStore: map[uuid.UUID][]Token{store: {{TokenStr: "device"}}}}, sender, nil)
	if _, err := worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if sender.sent["device"] != 0 {
		t.Fatal("active lease or duplicate enqueue caused delivery")
	}
	if err := db.Exec("UPDATE merchant_push_outbox SET claimed_at=now()-interval '5 minutes' WHERE id=?", id).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := worker.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if sender.sent["device"] != 1 {
		t.Fatal("expired lease should be recovered once")
	}
}
