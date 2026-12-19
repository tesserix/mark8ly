package assistedonboarding

import (
	"context"
	"fmt"
	"time"
)

// ClaimNotice leases one pending event. An empty ID drains the queue in order.
// A crash leaves a lease that expires. No database lock spans the Slack call.
func (r *gormRepository) ClaimNotice(ctx context.Context, id string) (*Notice, error) {
	var n Notice
	result := r.db.WithContext(ctx).Raw(`
 WITH next AS (
 SELECT e.request_id, s.name, s.slug, s.country_code
 FROM assisted_onboarding_events e
 JOIN assisted_onboarding_requests r ON (r.id,r.tenant_id,r.store_id)=(e.request_id,e.tenant_id,e.store_id)
 JOIN stores s ON (s.id,s.tenant_id)=(e.store_id,e.tenant_id)
 WHERE e.available_at<=now() AND r.status='requested' AND r.slack_notified_at IS NULL
 AND r.consent_at IS NOT NULL AND (?='' OR e.request_id=NULLIF(?,'')::uuid)
 ORDER BY e.available_at,e.request_id LIMIT 1 FOR UPDATE OF e SKIP LOCKED
 )
 UPDATE assisted_onboarding_events e SET attempts=attempts+1,available_at=now()+interval '1 minute'
 FROM next WHERE e.request_id=next.request_id
 RETURNING e.request_id,e.tenant_id,e.store_id,e.attempts AS attempt,e.data_files,e.image_files,
 next.name AS store_name,next.slug AS store_slug,next.country_code`, id, id).Scan(&n)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &n, nil
}

// The attempt number fences late acknowledgements from a previous lease.
func (r *gormRepository) FinishNotice(ctx context.Context, n Notice, delivered bool) error {
	result := r.db.WithContext(ctx).Exec(`
 WITH finished AS (
 UPDATE assisted_onboarding_events SET
 delivered_at=CASE WHEN ? THEN now() END,
 dead_lettered_at=CASE WHEN NOT ? AND attempts>=8 THEN now() END,
 available_at=CASE WHEN NOT ? AND attempts<8 THEN now()+interval '1 minute' * power(2,attempts-1) END
 WHERE request_id=? AND tenant_id=? AND store_id=? AND attempts=? AND available_at IS NOT NULL
 RETURNING request_id,delivered_at
 )
 UPDATE assisted_onboarding_requests r SET slack_notified_at=f.delivered_at
 FROM finished f WHERE r.id=f.request_id AND f.delivered_at IS NOT NULL`,
		delivered, delivered, delivered, n.RequestID, n.TenantID, n.StoreID, n.Attempt)
	if result.Error != nil {
		return fmt.Errorf("finish onboarding notice: %w", result.Error)
	}
	return nil
}

func (s *Service) deliver(ctx context.Context, id string) bool {
	if s.notifier == nil {
		return false
	}
	n, err := s.repo.ClaimNotice(ctx, id)
	if err != nil {
		s.log.Error("claim onboarding notice", "err", err)
		return false
	}
	if n == nil {
		return false
	}
	err = s.notifier.Notify(ctx, *n)
	if err != nil {
		s.log.Warn("onboarding notice failed", "request_id", n.RequestID, "attempt", n.Attempt)
	}
	if ack := s.repo.FinishNotice(ctx, *n, err == nil); ack != nil {
		s.log.Error("record onboarding delivery", "request_id", n.RequestID, "err", ack)
		return false
	}
	return err == nil
}

// RunNoticeWorker recovers missed deliveries, including submissions made while
// there was no webhook. A disabled notifier must never consume a retry.
func (s *Service) RunNoticeWorker(ctx context.Context) {
	if s.notifier == nil {
		return
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		for i := 0; i < 10 && ctx.Err() == nil; i++ {
			if !s.deliver(ctx, "") {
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
