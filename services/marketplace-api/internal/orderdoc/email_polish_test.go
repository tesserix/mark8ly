package orderdoc

import (
	"context"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestInvoice_ReplyLine_BothBranches(t *testing.T) {
	for _, tc := range []struct {
		name, contact string
		canReply      bool
	}{{"with support email", "help@acme-shop.com", true}, {"no support email", "", false}} {
		t.Run(tc.name, func(t *testing.T) {
			in := sampleInput("ORD-1")
			in.StoreContactEmail = tc.contact
			_, html, text, err := render(context.Background(), nil, KindInvoice, in, false)
			if err != nil {
				t.Fatal(err)
			}
			for kind, body := range map[string]string{"html": html, "txt": text} {
				if got := strings.Contains(body, "Reply to this email"); got != tc.canReply {
					t.Errorf("%s: contains reply sentence = %v, want %v", kind, got, tc.canReply)
				}
				if got := strings.Contains(body, "through their store"); got == tc.canReply {
					t.Errorf("%s: contains store fallback = %v, want %v", kind, got, !tc.canReply)
				}
			}
		})
	}
}

func TestInvoice_ShippedWording(t *testing.T) {
	in := sampleInput("ORD-2")
	_, html, text, _ := render(context.Background(), nil, KindInvoice, in, false)
	for _, b := range []string{html, text} {
		if !strings.Contains(b, "Your order is confirmed.") || !strings.Contains(b, "getting it ready") {
			t.Errorf("unshipped invoice lost its wording: %q", b)
		}
	}
	in.AlreadyShipped = true
	subject, html, text, _ := render(context.Background(), nil, KindInvoice, in, false)
	if subject != "Invoice for order ORD-2" {
		t.Errorf("subject = %q; a re-sent invoice must not say confirmed", subject)
	}
	for _, b := range []string{html, text} {
		if strings.Contains(b, "getting it ready") || strings.Contains(b, "Your order is confirmed.") {
			t.Errorf("shipped invoice still promises shipping: %q", b)
		}
		if !strings.Contains(b, "Your invoice") || !strings.Contains(b, "This is your invoice for order ORD-2.") {
			t.Errorf("shipped invoice missing new wording")
		}
	}
}

func TestMoney_InEmails(t *testing.T) {
	in := sampleInput("ORD-3")
	in.CurrencyCode = "INR"
	in.GrandTotal = decimal.RequireFromString("110000")
	in.RefundAmount = decimal.RequireFromString("1110.82")
	in.TotalRefunded = in.RefundAmount
	_, html, text, _ := render(context.Background(), nil, KindRefund, in, false)
	for _, b := range []string{html, text} {
		if !strings.Contains(b, "₹1,110.82") || !strings.Contains(b, "₹1,10,000.00") || strings.Contains(b, "INR") {
			t.Errorf("refund money wrong: %q", b)
		}
	}
}
