package payment

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateRazorpayKeys(t *testing.T) {
	secret := "ssssssssssssssssssssssss" // 24
	for _, tc := range []struct {
		name, id, secret, mode string
		wantID, wantSecret     string
		field, msg             string
	}{
		{name: "trims pasted whitespace", id: "  rzp_live_aaaaaaaaaaaaaa\n", secret: " " + secret + "\n", mode: "live",
			wantID: "rzp_live_aaaaaaaaaaaaaa", wantSecret: secret},
		{name: "test key in live mode", id: "rzp_test_aaaaaaaaaaaaaa", secret: secret, mode: "live",
			field: "mode", msg: "This is a test key. Switch to Test mode, or paste your Live keys."},
		{name: "live key in test mode", id: "rzp_live_aaaaaaaaaaaaaa", secret: secret, mode: "test",
			field: "mode", msg: "This is a live key. Switch to Live mode, or paste your Test keys."},
		{name: "stripe publishable key", id: "pk_live_51AbCdEf", secret: secret, mode: "live",
			field: "api_key", msg: "That looks like a Stripe key. Paste the Razorpay Key ID; it starts with rzp_live_ or rzp_test_."},
		{name: "stripe secret key", id: "sk_live_51AbCdEf", secret: secret, mode: "live",
			field: "api_key", msg: "That looks like a Stripe key. Paste the Razorpay Key ID; it starts with rzp_live_ or rzp_test_."},
		{name: "unknown key id", id: "hello", secret: secret, mode: "live",
			field: "api_key", msg: "Paste the Razorpay Key ID. It starts with rzp_live_ or rzp_test_."},
		{name: "short secret", id: "rzp_live_aaaaaaaaaaaaaa", secret: secret[:23], mode: "live",
			field: "secret_key", msg: "The Key Secret is 24 letters and numbers. Copy it again from Razorpay."},
		{name: "key id pasted as secret", id: "rzp_live_aaaaaaaaaaaaaa", secret: "rzp_live_aaaaaaaaaaaaaa", mode: "live",
			field: "secret_key", msg: "That is the Key ID. Paste the Key Secret in this box."},
		{name: "blank secret is not checked (kept on update)", id: "rzp_test_aaaaaaaaaaaaaa", secret: "", mode: "test",
			wantID: "rzp_test_aaaaaaaaaaaaaa", wantSecret: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, sec, err := ValidateRazorpayKeys(tc.id, tc.secret, tc.mode)
			if tc.field == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if id != tc.wantID || sec != tc.wantSecret {
					t.Fatalf("got %q %q", id, sec)
				}
				return
			}
			var ke *KeyError
			if !errors.As(err, &ke) {
				t.Fatalf("want *KeyError, got %v", err)
			}
			if ke.Field != tc.field || ke.Message != tc.msg {
				t.Fatalf("got %s %q", ke.Field, ke.Message)
			}
			if strings.Contains(ke.Error(), tc.secret) && tc.secret != "" {
				t.Fatal("error text contains the secret")
			}
		})
	}
}
