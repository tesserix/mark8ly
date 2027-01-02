package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// UnpaidCancelAfter is how long an online order may sit unpaid before it is
// cancelled and its stock returned. It must outlast every hosted payment page:
// a buyer who pays after the cancel is charged for a cancelled order, because
// cancelled cannot move back to confirmed. Stripe Checkout lives 24h by
// default and PayPal approval about 3h, so 25h clears both.
const UnpaidCancelAfter = 25 * time.Hour

// UnpaidCancelReason is recorded on the order_events row.
const UnpaidCancelReason = "Not paid within 25 hours"

// CancelUnpaid cancels online orders still pending and unpaid after olderThan,
// returning their stock through Cancel. It leaves alone any order whose
// payment is captured, authorised or still clearing, and any order that spent
// a gift card or loyalty points: Cancel does not give those back.
//
// shortcut: gift card / points orders stay pending for the seller to cancel by
// hand; sweep them too once Cancel restores those balances.
func (s *Service) CancelUnpaid(ctx context.Context, olderThan time.Duration, limit int) (int, error) {
	if limit <= 0 {
		limit = 200
	}
	var ids []uuid.UUID
	err := s.db.WithContext(ctx).Raw(`
		SELECT o.id FROM orders o
		 WHERE o.status = 'pending' AND o.payment_status = 'pending'
		   AND o.channel = 'online' AND o.deleted_at IS NULL
		   AND o.created_at < now() - ?::interval
		   AND NOT EXISTS (SELECT 1 FROM payment_transactions p
		                    WHERE p.order_id = o.id
		                      AND p.status IN ('captured', 'succeeded', 'authorized', 'processing', 'requires_capture'))
		   AND NOT EXISTS (SELECT 1 FROM gift_card_transactions g WHERE g.order_id = o.id)
		   AND NOT EXISTS (SELECT 1 FROM loyalty_transactions l WHERE l.order_id = o.id)
		 ORDER BY o.created_at
		 LIMIT ?`,
		fmt.Sprintf("%d seconds", int(olderThan.Seconds())), limit).Scan(&ids).Error
	if err != nil {
		return 0, fmt.Errorf("order: find unpaid: %w", err)
	}
	n := 0
	for _, id := range ids {
		if err := s.Cancel(ctx, nil, id, UnpaidCancelReason); err != nil {
			// Paid between the SELECT and the row lock: leave it confirmed.
			if errors.Is(err, apperrors.ErrInvalidTransition) {
				continue
			}
			return n, fmt.Errorf("order: cancel unpaid %s: %w", id, err)
		}
		n++
	}
	return n, nil
}
