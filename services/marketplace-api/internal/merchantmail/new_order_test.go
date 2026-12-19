package merchantmail

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/notification"
)

type nopMail struct{ calls int }

func (n *nopMail) Send(context.Context, email.TemplateID, string, map[string]any) error {
	n.calls++
	return nil
}

func TestOrderURL(t *testing.T) {
	m := &NewOrderMailer{admin: "https://{slug}-admin.mark8ly.com"}
	if got := m.orderURL("acme", "o-1"); got != "https://acme-admin.mark8ly.com/orders/o-1" {
		t.Fatalf("orderURL = %q", got)
	}
	if got := (&NewOrderMailer{}).orderURL("acme", "o-1"); got != "" {
		t.Fatalf("no template should give no link, got %q", got)
	}
}

// Only new_order is mailed; nothing touches the database for other types
// (db is nil here, so a query would panic).
func TestOnlyNewOrdersAreMailed(t *testing.T) {
	mail := &nopMail{}
	m := NewNewOrderMailer(nil, mail, "", nil)
	id := uuid.New()
	m.MailNotification(context.Background(), &notification.Notification{Type: notification.TypeLowStock, ResourceID: &id})
	m.MailNotification(context.Background(), &notification.Notification{Type: notification.TypeNewOrder})
	if mail.calls != 0 {
		t.Fatalf("sent %d emails", mail.calls)
	}
	if NewNewOrderMailer(nil, nil, "", nil) != nil {
		t.Fatal("no mail client should give no mailer")
	}
	var nilMailer *NewOrderMailer
	nilMailer.MailNotification(context.Background(), &notification.Notification{Type: notification.TypeNewOrder, ResourceID: &id})
}

func TestAssistedSetupMailerNeedsAClient(t *testing.T) {
	if NewAssistedSetupMailer(nil, nil, "", nil) != nil {
		t.Fatal("no mail client should give no mailer")
	}
}
