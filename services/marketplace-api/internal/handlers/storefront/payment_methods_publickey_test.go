package storefront

import "testing"

// The stored api_key is only public for Razorpay (its Key ID). For Stripe it
// is the seller's SECRET key (sk_…) and must never reach a shopper's browser;
// Stripe checkout is a hosted redirect and needs no key client-side.
func TestPublicKeyFor_OnlyRazorpayKeyIDIsPublic(t *testing.T) {
	for _, tc := range []struct{ provider, stored, want string }{
		{"razorpay", "rzp_live_aaaaaaaaaaaaaa", "rzp_live_aaaaaaaaaaaaaa"},
		{"stripe", "sk_live_xxxxxxxx", ""},
		{"stripe", "rk_live_xxxxxxxx", ""},
		{"paypal", "client-id", ""},
		{"unknown", "anything", ""},
	} {
		if got := publicKeyFor(tc.provider, tc.stored); got != tc.want {
			t.Errorf("publicKeyFor(%s, %q) = %q, want %q", tc.provider, tc.stored, got, tc.want)
		}
	}
}
