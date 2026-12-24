package storefront

import (
	"testing"

	"github.com/mark8ly/marketplace-api/internal/customer"
)

// The review author name is public, so a profile without a name must not
// fall back to anything taken from the email address.
func TestBuildCustomerName_NeverUsesTheEmail(t *testing.T) {
	first, last := "Asha", "Buyer"
	cases := []struct {
		name string
		p    customer.CustomerProfile
		want string
	}{
		{"full name", customer.CustomerProfile{Email: "asha+au@example.com", FirstName: &first, LastName: &last}, "Asha Buyer"},
		{"first only", customer.CustomerProfile{Email: "asha+au@example.com", FirstName: &first}, "Asha"},
		{"no name", customer.CustomerProfile{Email: "asha+au@example.com"}, "Customer"},
	}
	for _, tc := range cases {
		if got := buildCustomerName(&tc.p); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
