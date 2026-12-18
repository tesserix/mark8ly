package email

import (
	"fmt"
	"log/slog"
	"strings"
)

// Registered provider names. Adding a provider is three small steps:
//
//  1. write an adapter implementing Sender (one file — see resend.go for
//     the template) and give it a Name() so chain logs identify it;
//  2. register a factory in providerFactories below and append the name
//     to defaultOrder;
//  3. surface its API key in pkg/config and pass it through the keys map
//     in cmd/marketplace-api/main.go.
//
// Everything else — ordering, failover, logging, degraded modes — is
// generic and picks the new provider up automatically.
const (
	ProviderSendGrid = "sendgrid"
	ProviderResend   = "resend"
)

// defaultOrder is the chain ordering for providers not named in
// EMAIL_PRIMARY_PROVIDER. Listed explicitly (not map iteration) so chain
// composition is deterministic.
var defaultOrder = []string{ProviderSendGrid, ProviderResend}

// providerFactories build a provider adapter from its API key.
var providerFactories = map[string]func(apiKey string) Sender{
	ProviderSendGrid: func(k string) Sender { return NewSendGridSender(k) },
	ProviderResend:   func(k string) Sender { return NewResendSender(k) },
}

// Named is optionally implemented by providers so chain logs can identify
// them. Adapters should implement it; anything else falls back to its
// Go type name.
type Named interface{ Name() string }

func nameOf(s Sender) string {
	if n, ok := s.(Named); ok {
		return n.Name()
	}
	return fmt.Sprintf("%T", s)
}

// NewFromConfig builds the process-wide Sender. Called exactly once in
// main so log-vs-real selection lives in one place instead of being
// re-decided per mailer.
//
// keys maps provider name → API key (empty = not configured). order is
// the EMAIL_PRIMARY_PROVIDER value — a single provider name or a
// comma-separated preference list ("resend" or "resend,sendgrid").
// Providers named there send first, in that order; configured providers
// not named follow in defaultOrder. Unknown names are warned about and
// skipped, so a typo can never take mail down.
//
//   - ≥2 providers configured → FallbackSender chain in the resolved order
//   - 1 provider configured   → that provider alone (warn: no fallback)
//   - none configured         → LogSender (dev / CI — no emails sent)
//
// lead senders (SES on AWS, which needs no key) go before every keyed
// provider, so the keyed ones become their per-message fallback.
//
// Every mailer renders before this layer, so emails are identical on all
// providers and reordering is purely a config change.
func NewFromConfig(keys map[string]string, order string, log *slog.Logger, lead ...Sender) Sender {
	var (
		chain []Sender
		names []string
	)
	for _, s := range lead {
		chain = append(chain, s)
		names = append(names, nameOf(s))
	}
	for _, name := range resolveOrder(order, log) {
		if keys[name] == "" {
			continue
		}
		chain = append(chain, providerFactories[name](keys[name]))
		names = append(names, name)
	}

	switch len(chain) {
	case 0:
		log.Warn("email: no provider API keys set — using LogSender (no emails will be sent)")
		return &LogSender{Logger: log}
	case 1:
		log.Warn("email: single provider configured — no fallback",
			slog.String("provider", names[0]))
		return chain[0]
	default:
		log.Info("email: provider chain configured",
			slog.String("order", strings.Join(names, " → ")))
		return NewFallbackChain(log, chain...)
	}
}

// resolveOrder turns the EMAIL_PRIMARY_PROVIDER value into a full
// provider-name ordering: named (and known) providers first, then every
// remaining registered provider in defaultOrder.
func resolveOrder(order string, log *slog.Logger) []string {
	seen := make(map[string]bool, len(defaultOrder))
	var out []string
	for _, raw := range strings.Split(order, ",") {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" || seen[name] {
			continue
		}
		if _, ok := providerFactories[name]; !ok {
			log.Warn("email: unknown provider in EMAIL_PRIMARY_PROVIDER — skipping",
				slog.String("value", name))
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	for _, name := range defaultOrder {
		if !seen[name] {
			out = append(out, name)
		}
	}
	return out
}
