package payment

import (
	"regexp"
	"strings"
)

// KeyError is a seller-facing problem with keys pasted into payment settings.
// Field names the form field; Message is shown to the seller as is.
type KeyError struct {
	Field   string
	Message string
}

func (e *KeyError) Error() string { return e.Field + ": " + e.Message }

var (
	razorpayKeyID     = regexp.MustCompile(`^rzp_(live|test)_[A-Za-z0-9]{14}$`)
	razorpayKeySecret = regexp.MustCompile(`^[A-Za-z0-9]{24}$`)
)

// ValidateRazorpayKeys checks pasted Razorpay keys before anything is stored
// or sent to Razorpay. Whitespace from copying is trimmed. An empty keySecret
// is not checked: on an update it means "keep the stored secret".
func ValidateRazorpayKeys(keyID, keySecret, mode string) (string, string, error) {
	keyID, keySecret = strings.TrimSpace(keyID), strings.TrimSpace(keySecret)
	switch {
	case strings.HasPrefix(keyID, "pk_") || strings.HasPrefix(keyID, "sk_") || strings.HasPrefix(keyID, "rk_"):
		return "", "", &KeyError{"api_key", "That looks like a Stripe key. Paste the Razorpay Key ID; it starts with rzp_live_ or rzp_test_."}
	case !razorpayKeyID.MatchString(keyID):
		return "", "", &KeyError{"api_key", "Paste the Razorpay Key ID. It starts with rzp_live_ or rzp_test_."}
	case strings.HasPrefix(keyID, "rzp_test_") && mode != "test":
		return "", "", &KeyError{"mode", "This is a test key. Switch to Test mode, or paste your Live keys."}
	case strings.HasPrefix(keyID, "rzp_live_") && mode != "live":
		return "", "", &KeyError{"mode", "This is a live key. Switch to Live mode, or paste your Test keys."}
	}
	if keySecret == "" {
		return keyID, "", nil
	}
	if strings.HasPrefix(keySecret, "rzp_") {
		return "", "", &KeyError{"secret_key", "That is the Key ID. Paste the Key Secret in this box."}
	}
	if !razorpayKeySecret.MatchString(keySecret) {
		return "", "", &KeyError{"secret_key", "The Key Secret is 24 letters and numbers. Copy it again from Razorpay."}
	}
	return keyID, keySecret, nil
}
