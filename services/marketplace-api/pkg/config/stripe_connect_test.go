package config

import "testing"

func TestStripeConnectEnabledNeedsAllThree(t *testing.T) {
	full := Config{StripeConnectSecretKey: "sk", StripeConnectClientID: "ca_1", StripeConnectWebhookSecret: "whsec"}
	if !full.StripeConnectEnabled() {
		t.Fatal("all three set: want enabled")
	}
	for name, c := range map[string]Config{
		"no key":     {StripeConnectClientID: "ca_1", StripeConnectWebhookSecret: "whsec"},
		"no client":  {StripeConnectSecretKey: "sk", StripeConnectWebhookSecret: "whsec"},
		"no webhook": {StripeConnectSecretKey: "sk", StripeConnectClientID: "ca_1"},
	} {
		if c.StripeConnectEnabled() {
			t.Errorf("%s: want disabled", name)
		}
	}
}

func TestSquareConnectEnabledNeedsAllThree(t *testing.T) {
	full := Config{SquareAppID: "sandbox-sq0idb-x", SquareAppSecret: "s", SquareWebhookSignatureKey: "k"}
	if !full.SquareConnectEnabled() {
		t.Fatal("all three set: want enabled")
	}
	for _, c := range []Config{
		{SquareAppSecret: "s", SquareWebhookSignatureKey: "k"},
		{SquareAppID: "a", SquareWebhookSignatureKey: "k"},
		{SquareAppID: "a", SquareAppSecret: "s"},
	} {
		if c.SquareConnectEnabled() {
			t.Errorf("%+v: want disabled", c)
		}
	}
}
