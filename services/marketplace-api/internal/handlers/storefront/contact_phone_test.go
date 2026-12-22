package storefront

import "testing"

func TestValidContactPhone(t *testing.T) {
	for _, ok := range []string{"", "+91 98200 12345", "9820012345", "+61 (04) 6904-4601", "020 7946 0958"} {
		if !validContactPhone(ok) {
			t.Errorf("%q should be accepted", ok)
		}
	}
	// The first is what a doubled paste saved on dev (F64).
	for _, bad := range []string{"+91 98200 123459820012345", "12345", "call me", "98200x12345", "++9198200"} {
		if validContactPhone(bad) {
			t.Errorf("%q should be refused", bad)
		}
	}
}
