package shippingconnect

import (
	"context"
	"errors"
	"strings"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
)

func NewStripeStore(fallback carriersecrets.Store, api carriersecrets.RoleAssumer, connector Connector, target carriersecrets.CredentialTarget) carriersecrets.Store {
	return carriersecrets.NewStripeReader(fallback, api, target, func(ctx context.Context, tenant, store, generation, field, value string) error {
		if connector == nil || !ValidStripeValue(target, field, value) {
			return errors.New("invalid Stripe credential")
		}
		out := connector.Connect(ctx, Input{TenantID: tenant, StoreID: store, GrantID: generation, StripeField: field, APIKey: value})
		if out.Status != "ready" || out.Error != "" {
			return errors.New("Stripe provisioning failed")
		}
		return nil
	})
}
func ValidStripeValue(target carriersecrets.CredentialTarget, field, value string) bool {
	if target.Account() == "" || !ValidKey(value) {
		return false
	}
	switch field {
	case "api_key":
		return len(value) > len("rk_test_") && (strings.HasPrefix(value, "rk_"+target.Mode()+"_") || strings.HasPrefix(value, "sk_"+target.Mode()+"_"))
	case "webhook_secret":
		return len(value) > len("whsec_") && strings.HasPrefix(value, "whsec_")
	}
	return false
}
