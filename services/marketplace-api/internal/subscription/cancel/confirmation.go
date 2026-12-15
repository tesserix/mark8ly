package cancel

import (
	"context"

	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/subscription"
)

// WithMailer sends the "subscription cancelled" confirmation after a
// cancellation is scheduled. Without it nothing is mailed.
func (s *Service) WithMailer(m email.Client) *Service {
	if s == nil || m == nil {
		return s
	}
	cp := *s
	cp.mailer = m
	return &cp
}

// sendConfirmation mails the merchant's billing address. Best effort: the
// cancellation already happened, so a mail failure is logged, not returned.
func (s *Service) sendConfirmation(ctx context.Context, sub *subscription.StoreSubscription, endsOn string) {
	if s.mailer == nil || sub == nil || sub.Email == nil {
		return
	}
	err := s.mailer.Send(ctx, email.TemplateSubscriptionCancelled, *sub.Email, map[string]any{
		"store_id":   sub.StoreID.String(),
		"tenant_id":  sub.TenantID.String(),
		"store_name": subscription.StoreNameFor(ctx, s.db, sub.StoreID),
		"ends_on":    endsOn,
	})
	if err != nil {
		s.logger.Warn("cancel: confirmation email not sent",
			"store_id", sub.StoreID, "tenant_id", sub.TenantID, "err", err)
	}
}
