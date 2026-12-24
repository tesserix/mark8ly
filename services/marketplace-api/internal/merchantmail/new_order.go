// Package merchantmail emails merchants about store events that would
// otherwise reach them only in-app or by push.
package merchantmail

import (
	"context"
	"github.com/mark8ly/marketplace-api/pkg/money"
	"log/slog"
	"strings"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/notification"
)

// NewOrderMailer sends TemplateNewOrder to the store's billing address
// (store_subscriptions.email, the address every merchant email uses).
type NewOrderMailer struct {
	db     *gorm.DB
	mail   email.Client
	admin  string // ADMIN_BASE_URL_TEMPLATE, e.g. https://{slug}-admin.mark8ly.com; empty omits the link
	logger *slog.Logger
}

// NewNewOrderMailer returns nil when there is no mail client.
func NewNewOrderMailer(db *gorm.DB, mail email.Client, adminURLTemplate string, logger *slog.Logger) *NewOrderMailer {
	if mail == nil {
		return nil
	}
	return &NewOrderMailer{db: db, mail: mail, admin: adminURLTemplate, logger: logger}
}

type orderFacts struct {
	OrderNumber  string
	GrandTotal   decimal.Decimal
	GiftCards    decimal.Decimal // paid by gift card; grand_total is net of it
	CurrencyCode string
	StoreName    string
	Slug         string
	Email        *string
}

// MailNotification implements notification.Mailer. Best effort: the order
// exists either way, so failures are logged, never returned.
func (m *NewOrderMailer) MailNotification(ctx context.Context, n *notification.Notification) {
	if m == nil || n.Type != notification.TypeNewOrder || n.ResourceID == nil {
		return
	}
	var f orderFacts
	err := m.db.WithContext(ctx).Raw(`
		SELECT o.order_number, o.grand_total, o.currency_code,
		       COALESCE((SELECT -SUM(t.amount) FROM gift_card_transactions t
		                 WHERE t.order_id = o.id AND t.type = 'redeem'), 0) AS gift_cards,
		       s.name AS store_name, s.slug, sub.email
		FROM orders o
		JOIN stores s ON s.id = o.store_id
		LEFT JOIN store_subscriptions sub ON sub.store_id = o.store_id
		WHERE o.id = ? AND o.store_id = ?
		LIMIT 1`, *n.ResourceID, n.StoreID).Scan(&f).Error
	if err != nil || f.OrderNumber == "" {
		m.warn("order not found", n, err)
		return
	}
	if f.Email == nil {
		return // no merchant address on file; the in-app notification and push still went out
	}
	data := map[string]any{
		"store_id":     n.StoreID.String(),
		"tenant_id":    n.TenantID.String(),
		"store_name":   f.StoreName,
		"order_number": f.OrderNumber,
		"order_total":  money.Format(f.GrandTotal.Add(f.GiftCards), f.CurrencyCode),
		"order_url":    m.orderURL(f.Slug, n.ResourceID.String()),
	}
	if err := m.mail.Send(ctx, email.TemplateNewOrder, *f.Email, data); err != nil {
		m.warn("send failed", n, err)
	}
}

func (m *NewOrderMailer) orderURL(slug, orderID string) string {
	if m.admin == "" || slug == "" {
		return ""
	}
	return strings.ReplaceAll(m.admin, "{slug}", slug) + "/orders/" + orderID
}

func (m *NewOrderMailer) warn(msg string, n *notification.Notification, err error) {
	if m.logger == nil {
		return
	}
	args := []any{"store_id", n.StoreID.String()}
	if err != nil {
		args = append(args, "err", err.Error())
	}
	m.logger.Warn("new order email: "+msg, args...)
}
