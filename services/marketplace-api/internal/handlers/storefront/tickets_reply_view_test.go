package storefront

import (
	"testing"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/ticket"
)

// A merchant or platform reply must not show the shopper who wrote it: the
// author name is often the staff member's email (found in the 21 Dec 2026
// dev test). The shopper's own replies keep their name.
func TestTicketReplyView_HidesSupportAuthor(t *testing.T) {
	for _, at := range []ticket.AuthorType{ticket.AuthorTypeMerchant, ticket.AuthorTypePlatform} {
		v := ticketReplyView(ticket.TicketReply{ID: uuid.New(), AuthorType: at, AuthorName: "owner+x@example.com"})
		if v.AuthorType != "support" || v.AuthorName != "" {
			t.Fatalf("%s: got type=%q name=%q, want support with no name", at, v.AuthorType, v.AuthorName)
		}
	}
	v := ticketReplyView(ticket.TicketReply{ID: uuid.New(), AuthorType: ticket.AuthorTypeCustomer, AuthorName: "Test Buyer"})
	if v.AuthorType != "customer" || v.AuthorName != "Test Buyer" {
		t.Fatalf("customer reply: got %+v", v)
	}
}
