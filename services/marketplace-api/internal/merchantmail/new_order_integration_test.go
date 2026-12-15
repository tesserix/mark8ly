//go:build integration

package merchantmail

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

type capturingMail struct {
	to   string
	data map[string]any
	n    int
}

func (c *capturingMail) Send(_ context.Context, template email.TemplateID, to string, data map[string]any) error {
	c.n++
	c.to, c.data = to, data
	return nil
}

// The query must find the order, the store's name and slug, and the billing
// address, and the email must carry them.
func TestNewOrderMailer_SendsTheOrderToTheBillingAddress(t *testing.T) {
	db := testdb.NewDB(t, "orders", "store_subscriptions", "stores")
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)

	addr := "owner@example.com"
	require.NoError(t, db.Create(&subscription.StoreSubscription{
		ID: uuid.New(), TenantID: tenantID, StoreID: storeID, StripeCustomerID: "cus_" + uuid.NewString()[:8],
		Plan: subscription.PlanStudio, Status: subscription.StatusTrialing,
		SubscriptionPeriod: subscription.PeriodMonthly, PriceTier: subscription.PriceTierDeveloped, Email: &addr,
	}).Error)
	o := order.Order{
		TenantID: tenantID, StoreID: storeID, OrderNumber: "M-TST-" + uuid.NewString()[:6],
		IdempotencyKey: "test-" + uuid.NewString(), CustomerEmail: "buyer@example.com",
		Subtotal: decimal.NewFromInt(48), GrandTotal: decimal.NewFromInt(48), CurrencyCode: "AUD", PlacedAt: time.Now(),
	}
	require.NoError(t, db.Create(&o).Error)

	mail := &capturingMail{}
	NewNewOrderMailer(db, mail, "https://{slug}-admin.example.com", nil).MailNotification(context.Background(),
		&notification.Notification{TenantID: tenantID, StoreID: storeID, Type: notification.TypeNewOrder, ResourceID: &o.ID})

	require.Equal(t, 1, mail.n)
	assert.Equal(t, addr, mail.to)
	assert.Equal(t, o.OrderNumber, mail.data["order_number"])
	assert.Equal(t, "AUD 48.00", mail.data["order_total"])
	assert.Contains(t, mail.data["order_url"], "-admin.example.com/orders/"+o.ID.String())
	assert.NotEmpty(t, mail.data["store_name"])
}
