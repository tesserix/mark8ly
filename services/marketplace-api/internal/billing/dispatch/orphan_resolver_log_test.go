package dispatch

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/webhookevents"
)

// retryCapRepo is a stand-in that reports every attempt as already at the retry cap.
type retryCapRepo struct {
	webhookevents.Repository
	flagged []string
}

func (r *retryCapRepo) GetUnprocessed(context.Context, *gorm.DB, int) ([]webhookevents.StripeWebhookEvent, error) {
	// No customer in the payload: the store lookup fails before touching a database.
	return []webhookevents.StripeWebhookEvent{{EventID: "evt_test_cap", EventType: "invoice.paid", Payload: []byte(`{}`)}}, nil
}

func (r *retryCapRepo) IncrementRetry(context.Context, *gorm.DB, string, string) (int, error) {
	return 6, nil
}

func (r *retryCapRepo) FlagManualReview(_ context.Context, _ *gorm.DB, eventID, _ string) error {
	r.flagged = append(r.flagged, eventID)
	return nil
}

// The ManualReview alarm counts this log line (infra/aws/scripts/log-alarms.mjs). Before it, the
// cron path flagged events silently and only the webhook endpoint's own cap was visible.
func TestOrphanResolverLogsWhenItFlagsManualReview(t *testing.T) {
	var out bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	repo := &retryCapRepo{}
	if err := NewOrphanResolver(OrphanConfig{Repo: repo}).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(repo.flagged) != 1 {
		t.Fatalf("flagged %v, want the one event", repo.flagged)
	}
	var rec map[string]any
	if err := json.Unmarshal(out.Bytes(), &rec); err != nil {
		t.Fatalf("want one JSON log line, got %q", out.String())
	}
	if rec["level"] != "ERROR" || rec["msg"] != "orphan: event flagged for manual review" || rec["event_id"] != "evt_test_cap" {
		t.Errorf("log line = %v", rec)
	}
}
