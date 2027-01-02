package payment

import (
	"fmt"
	"strings"
)

// NewGateway is a factory function that returns the correct Gateway
// implementation for the given provider name. Mode is normalized and
// validated fail-closed: an unrecognized value (typo like "prod") is
// rejected rather than silently defaulting to the live endpoint. "sandbox"
// is accepted as an alias for "test" (PayPal's terminology); empty stays
// "live" to preserve existing gateway-config behaviour.
func NewGateway(provider, apiKey, secretKey, mode string) (Gateway, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "", "live":
		m = "live"
	case "test", "sandbox":
		m = "test"
	default:
		return nil, fmt.Errorf("payment: invalid gateway mode %q (want live|test)", mode)
	}
	switch strings.ToLower(provider) {
	case "stripe":
		return NewStripeGateway(apiKey, secretKey, m), nil
	case "razorpay":
		return NewRazorpayGateway(apiKey, secretKey, m), nil
	case "paypal":
		return NewPayPalGateway(apiKey, secretKey, m), nil
	case "square":
		// apiKey is the seller's OAuth access token; the refresh token is not needed here.
		return NewSquareGateway(apiKey, m), nil
	default:
		return nil, fmt.Errorf("unsupported payment provider: %s", provider)
	}
}

// NewGatewayForConfig builds the gateway for a stored config row. A Stripe row
// with a connected account uses the platform key on that account; every
// other row uses its own keys.
func NewGatewayForConfig(provider, apiKey, secretKey, mode, stripeAccountID, platformKey string) (Gateway, error) {
	if strings.EqualFold(provider, "stripe") && stripeAccountID != "" {
		if platformKey == "" {
			return nil, fmt.Errorf("payment: stripe account %s connected but the platform key is not configured", stripeAccountID)
		}
		g, err := NewGateway(provider, platformKey, secretKey, mode)
		if err != nil {
			return nil, err
		}
		sg := g.(*StripeGateway)
		sg.accountID = stripeAccountID
		return sg, nil
	}
	return NewGateway(provider, apiKey, secretKey, mode)
}

// ResolveForCountry filters the provided gateways to those that support
// the given ISO 3166-1 alpha-2 country code. The order of the input
// slice is preserved so callers can express preference via ordering.
func ResolveForCountry(countryCode string, gateways []Gateway) []Gateway {
	code := strings.ToUpper(countryCode)
	var matched []Gateway
	for _, gw := range gateways {
		for _, c := range gw.SupportedCountries() {
			if c == code {
				matched = append(matched, gw)
				break
			}
		}
	}
	return matched
}
