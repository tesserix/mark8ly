package subscription

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// UpdateTenantBillingEmail points every subscription of tenantID at a new
// billing email, in the database and on each distinct Stripe customer.
// Only the address changes: plan, status and periods are untouched. It is
// safe to repeat. stripeUpdate may be nil when Stripe billing is off.
func UpdateTenantBillingEmail(ctx context.Context, db *gorm.DB, stripeUpdate func(ctx context.Context, customerID, email string) error, tenantID, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	var customers []string
	err := db.WithContext(ctx).Raw(`
		UPDATE store_subscriptions SET email = ?, updated_at = now()
		WHERE tenant_id = ?
		RETURNING stripe_customer_id`, email, tenantID).Scan(&customers).Error
	if err != nil {
		return fmt.Errorf("subscription: update tenant billing email: %w", err)
	}
	if stripeUpdate == nil {
		return nil
	}
	seen := map[string]bool{}
	for _, cus := range customers {
		if !strings.HasPrefix(cus, "cus_") || seen[cus] {
			continue
		}
		seen[cus] = true
		if err := stripeUpdate(ctx, cus, email); err != nil {
			return fmt.Errorf("subscription: update stripe customer email: %w", err)
		}
	}
	return nil
}
