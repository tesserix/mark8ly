package subscription

// store_name.go — the merchant-facing store name for email copy.
//
// The crons load StoreSubscription rows, which carry no name; the name lives
// in the local `stores` projection. A scalar lookup per row is acceptable on
// the reminder paths, which process tens of rows daily. The dunning ladder
// joins instead, being the higher-volume path.

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// StoreNameFor returns the store's display name, or "your store" when the
// local projection has no row yet. Never returns an error: a cosmetic field
// must not be able to stop a billing email.
func StoreNameFor(ctx context.Context, db *gorm.DB, storeID uuid.UUID) string {
	var name string
	err := db.WithContext(ctx).
		Raw(`SELECT name FROM stores WHERE id = ?`, storeID).
		Scan(&name).Error
	if err != nil || name == "" {
		return "your store"
	}
	return name
}

// BillingURL returns the store's Settings -> Billing URL built from
// adminURLTemplate (ADMIN_BASE_URL_TEMPLATE, with a "{slug}" placeholder), or
// "" when the template or the store's slug is unavailable — the email then
// omits its CTA. Never returns an error, for the same reason as StoreNameFor.
func BillingURL(ctx context.Context, db *gorm.DB, adminURLTemplate string, tenantID, storeID uuid.UUID) string {
	origin := AdminOrigin(ctx, db, adminURLTemplate, tenantID, storeID)
	if origin == "" {
		return ""
	}
	return origin + "/settings/billing"
}

// AdminOrigin returns adminURLTemplate with the store's slug substituted, or
// "" when the template or the slug is unavailable.
func AdminOrigin(ctx context.Context, db *gorm.DB, adminURLTemplate string, tenantID, storeID uuid.UUID) string {
	if adminURLTemplate == "" {
		return ""
	}
	var slug string
	if err := db.WithContext(ctx).
		Raw(`SELECT slug FROM stores WHERE id = ? AND tenant_id = ?`, storeID, tenantID).
		Scan(&slug).Error; err != nil || slug == "" {
		return ""
	}
	return strings.ReplaceAll(adminURLTemplate, "{slug}", slug)
}
