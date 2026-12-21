package ticket

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/platform/slack"
)

// FeatureNotice is what the support channel sees about a feature request.
// The submitter's contact details stay out of Slack.
type FeatureNotice struct {
	TicketID     uuid.UUID
	TenantID     uuid.UUID
	StoreID      uuid.UUID
	TicketNumber string
	Subject      string
	StoreName    string
	StoreSlug    string
	Attempt      int
}

// FeatureNotifier posts a feature-request notice.
type FeatureNotifier interface {
	NotifyFeatureRequest(ctx context.Context, n FeatureNotice) error
}

// NewSlackFeatureNotifier posts to the support channel's webhook.
func NewSlackFeatureNotifier(post slack.Poster, stage string) FeatureNotifier {
	return slackFeatureNotifier{post: post, stage: stage}
}

type slackFeatureNotifier struct {
	post  slack.Poster
	stage string
}

func (n slackFeatureNotifier) NotifyFeatureRequest(ctx context.Context, v FeatureNotice) error {
	var b strings.Builder
	b.WriteString(":bulb: *Feature request*")
	for _, f := range [][2]string{
		{"Environment", n.stage}, {"Request", v.Subject}, {"Store", v.StoreName}, {"Slug", v.StoreSlug},
		{"Ticket", v.TicketNumber}, {"Ticket ID", v.TicketID.String()}, {"Store ID", v.StoreID.String()},
	} {
		if f[1] != "" {
			b.WriteString("\n*" + f[0] + ":* " + slack.Text(f[1]))
		}
	}
	return n.post(ctx, "mark8ly-feature-"+v.TicketID.String(), b.String())
}

// WithFeatureNotifier enables Slack notices for feature requests. nil leaves them off.
func (s *Service) WithFeatureNotifier(n FeatureNotifier) *Service {
	s.features = n
	return s
}

const featureNoticeMaxAttempts = 8

// claimFeatureNotice leases one pending notice (id narrows it; uuid.Nil takes the oldest).
// The lease is the pushed-back available time, so no lock spans the Slack call. Only rows
// whose store still exists are picked: an orphan at the head would otherwise block the queue.
func (s *Service) claimFeatureNotice(ctx context.Context, id uuid.UUID) (*FeatureNotice, error) {
	var n FeatureNotice
	res := s.db.WithContext(ctx).Raw(`
 WITH next AS (
 SELECT t.id, st.name, st.slug FROM support_tickets t
 JOIN stores st ON st.id = t.store_id AND st.tenant_id = t.tenant_id
 WHERE t.slack_available_at <= now() AND t.slack_notified_at IS NULL AND t.kind = 'feature_request'
 AND t.slack_attempts < ? AND (?::uuid IS NULL OR t.id = ?::uuid)
 ORDER BY t.slack_available_at, t.id LIMIT 1 FOR UPDATE OF t SKIP LOCKED
 )
 UPDATE support_tickets t SET slack_attempts = t.slack_attempts + 1,
 slack_available_at = now() + interval '1 minute' * power(2, t.slack_attempts)
 FROM next
 WHERE t.id = next.id
 RETURNING t.id AS ticket_id, t.tenant_id, t.store_id, t.ticket_number, t.subject,
 next.name AS store_name, next.slug AS store_slug, t.slack_attempts AS attempt`,
		featureNoticeMaxAttempts, nullableID(id), nullableID(id)).Scan(&n)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, res.Error
	}
	return &n, nil
}

// finishFeatureNotice records the outcome. The attempt number fences a late
// acknowledgement from an earlier lease; after the last attempt the row stops queueing.
func (s *Service) finishFeatureNotice(ctx context.Context, n FeatureNotice, delivered bool) error {
	res := s.db.WithContext(ctx).Exec(`
 UPDATE support_tickets SET
 slack_notified_at = CASE WHEN ? THEN now() END,
 slack_available_at = CASE WHEN ? OR slack_attempts >= ? THEN NULL ELSE slack_available_at END
 WHERE id = ? AND slack_attempts = ? AND slack_notified_at IS NULL`,
		delivered, delivered, featureNoticeMaxAttempts, n.TicketID, n.Attempt)
	if res.Error != nil {
		return fmt.Errorf("finish feature notice: %w", res.Error)
	}
	return nil
}

func (s *Service) deliverFeatureNotice(ctx context.Context, id uuid.UUID) bool {
	if s.features == nil {
		return false
	}
	n, err := s.claimFeatureNotice(ctx, id)
	if err != nil {
		s.logger.Error("claim feature notice", "err", err)
		return false
	}
	if n == nil {
		return false
	}
	err = s.features.NotifyFeatureRequest(ctx, *n)
	if err != nil {
		s.logger.Warn("feature notice failed", "ticket_id", n.TicketID, "attempt", n.Attempt)
	}
	if ack := s.finishFeatureNotice(ctx, *n, err == nil); ack != nil {
		s.logger.Error("record feature notice", "ticket_id", n.TicketID, "err", ack)
		return false
	}
	return err == nil
}

// RunFeatureNoticeWorker retries notices that failed or were made while Slack was off.
func (s *Service) RunFeatureNoticeWorker(ctx context.Context) {
	if s.features == nil {
		return
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		for i := 0; i < 10 && ctx.Err() == nil; i++ {
			if !s.deliverFeatureNotice(ctx, uuid.Nil) {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func nullableID(id uuid.UUID) *string {
	if id == uuid.Nil {
		return nil
	}
	v := id.String()
	return &v
}
