package storefront

import (
	"context"
	"log/slog"
	"strings"

	"gorm.io/gorm"
)

// recordMarketingOptIn stores a buyer's checkout consent on their customer
// profile for this store, creating a guest profile when they have none (the
// same row a later sign-in reuses). Best-effort: the order already exists,
// so a failure is logged rather than failing checkout.
func recordMarketingOptIn(ctx context.Context, db *gorm.DB, tenantID, storeID, email string, logger *slog.Logger) {
	err := db.WithContext(ctx).Exec(`INSERT INTO customer_profiles (tenant_id, store_id, email, marketing_opt_in)
		VALUES (?, ?, ?, true)
		ON CONFLICT (store_id, email) DO UPDATE SET marketing_opt_in = true, updated_at = now()`,
		tenantID, storeID, strings.ToLower(strings.TrimSpace(email))).Error
	if err != nil && logger != nil {
		logger.Warn("checkout: marketing opt-in not recorded", "store_id", storeID, "err", err)
	}
}
