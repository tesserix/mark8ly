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
	"github.com/mark8ly/marketplace-api/internal/giftcard"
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
	assert.Equal(t, "A$48.00", mail.data["order_total"])
	assert.Contains(t, mail.data["order_url"], "-admin.example.com/orders/"+o.ID.String())
	assert.NotEmpty(t, mail.data["store_name"])
}

// F173: grand_total is net of gift cards, so an order paid entirely by gift
// card is stored as 0.00. The email must show the order total.
func TestNewOrderMailer_TotalIncludesGiftCardPayment(t *testing.T) {
	db := testdb.NewDB(t, "orders", "store_subscriptions", "stores", "gift_cards", "gift_card_transactions")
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
		Subtotal: decimal.NewFromInt(40), GrandTotal: decimal.Zero, CurrencyCode: "AUD", PlacedAt: time.Now(),
	}
	require.NoError(t, db.Create(&o).Error)
	gc := giftcard.GiftCard{
		TenantID: tenantID, StoreID: storeID, Code: "GC" + uuid.NewString()[:8],
		InitialBalance: decimal.NewFromInt(100), CurrentBalance: decimal.NewFromInt(60),
		CurrencyCode: "AUD", Status: giftcard.StatusActive,
	}
	require.NoError(t, db.Create(&gc).Error)
	require.NoError(t, db.Create(&giftcard.Transaction{
		TenantID: tenantID, GiftCardID: gc.ID, OrderID: &o.ID, Type: giftcard.TxnRedeem,
		Amount: decimal.NewFromInt(-40), BalanceAfter: decimal.NewFromInt(60),
	}).Error)

	mail := &capturingMail{}
	NewNewOrderMailer(db, mail, "", nil).MailNotification(context.Background(),
		&notification.Notification{TenantID: tenantID, StoreID: storeID, Type: notification.TypeNewOrder, ResourceID: &o.ID})

	require.Equal(t, 1, mail.n)
	assert.Equal(t, "A$40.00", mail.data["order_total"])
}
