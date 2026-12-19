//go:build integration

package merchantmail

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

type templateMail struct {
	capturingMail
	template email.TemplateID
}

func (c *templateMail) Send(ctx context.Context, template email.TemplateID, to string, data map[string]any) error {
	c.template = template
	return c.capturingMail.Send(ctx, template, to, data)
}

func TestAssistedSetupMailer_MailsTheOwnerWithTheReviewLink(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	addr := "owner@example.com"
	require.NoError(t, db.Create(&subscription.StoreSubscription{
		ID: uuid.New(), TenantID: tenantID, StoreID: storeID, StripeCustomerID: "cus_" + uuid.NewString()[:8],
		Plan: subscription.PlanStudio, Status: subscription.StatusTrialing,
		SubscriptionPeriod: subscription.PeriodMonthly, PriceTier: subscription.PriceTierDeveloped, Email: &addr,
	}).Error)
	sent := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	req := assistedonboarding.Request{ID: uuid.NewString(), TenantID: tenantID.String(), StoreID: storeID.String(),
		Status: assistedonboarding.StatusReadyForReview, ReviewRequestedAt: &sent}

	mail := &templateMail{}
	m := NewAssistedSetupMailer(db, mail, "https://{slug}-admin.example.com", nil)
	m.MailOwner(context.Background(), assistedonboarding.MailReviewReady, req)
	require.Equal(t, 1, mail.n)
	assert.Equal(t, email.TemplateAssistedSetupReviewReady, mail.template)
	assert.Equal(t, addr, mail.to)
	assert.Equal(t, "8 December 2026", mail.data["auto_approve_on"])
	assert.Regexp(t, `^https://.+-admin\.example\.com/support/assisted-setup$`, mail.data["review_url"])
	assert.NotEmpty(t, mail.data["store_name"])

	m.MailOwner(context.Background(), assistedonboarding.MailAutoApproved, req)
	assert.Equal(t, email.TemplateAssistedSetupAutoApproved, mail.template)

	other := req
	other.TenantID = uuid.NewString()
	m.MailOwner(context.Background(), assistedonboarding.MailReviewReady, other)
	assert.Equal(t, 2, mail.n, "a request whose tenant does not own the store mails nobody")
}
