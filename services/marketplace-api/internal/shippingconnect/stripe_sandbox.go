package shippingconnect

import (
	"context"
	"errors"
	"strings"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
)

func NewSandboxStore(fallback carriersecrets.Store, api carriersecrets.RoleAssumer, connector Connector) carriersecrets.Store {
	return carriersecrets.NewStripeSandboxReader(fallback, api, func(ctx context.Context, tenant, store, generation, field, value string) error {
		if connector == nil || !ValidSandboxValue(field, value) {
			return errors.New("invalid Stripe sandbox credential")
		}
		out := connector.Connect(ctx, Input{TenantID: tenant, StoreID: store, GrantID: generation, StripeField: field, APIKey: value})
		if out.Status != "ready" || out.Error != "" {
			return errors.New("Stripe sandbox provisioning failed")
		}
		return nil
	})
}
func ValidSandboxValue(field, value string) bool {
	if !ValidKey(value) {
		return false
	}
	switch field {
	case "api_key":
		return strings.HasPrefix(value, "rk_test_") || strings.HasPrefix(value, "sk_test_")
	case "webhook_secret":
		return strings.HasPrefix(value, "whsec_")
	}
	return false
}
