package giftcard

import (
	"context"
	"strings"
	"testing"
)

func TestDelivery_ReplyLineAndMoney(t *testing.T) {
	for _, contact := range []string{"", "help@acme-shop.com"} {
		in := sampleDeliveryInput()
		in.Theme.StoreContactEmail = contact
		_, html, text, err := renderDelivery(context.Background(), nil, in)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range []string{html, text} {
			if got := strings.Contains(b, "Reply to this email"); got != (contact != "") {
				t.Errorf("contact %q: reply sentence = %v", contact, got)
			}
			if contact == "" && !strings.Contains(b, "through ") {
				t.Errorf("missing fallback sentence")
			}
		}
	}
}
