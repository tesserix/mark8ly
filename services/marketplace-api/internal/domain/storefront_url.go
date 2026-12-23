package domain

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// StorefrontBaseURL is the origin customer emails should link to: the store's
// custom domain when it is live (status and ssl_status both active), else the
// {slug} template with a trailing slash trimmed. Customer sessions are scoped
// to the host they signed in on, so a branded shopper must not be sent to the
// mark8ly subdomain. A lookup error falls back to the template. With several
// live domains the most recently verified wins (there is no primary flag).
func StorefrontBaseURL(ctx context.Context, db *gorm.DB, storeID uuid.UUID, slug, template string) string {
	if db != nil && storeID != uuid.Nil {
		var host string
		err := db.WithContext(ctx).Raw(`
			SELECT domain FROM custom_domains
			 WHERE store_id = ? AND status = 'active' AND ssl_status = 'active'
			 ORDER BY verified_at DESC NULLS LAST, created_at DESC LIMIT 1`, storeID).Row().Scan(&host)
		if err == nil && strings.TrimSpace(host) != "" {
			return "https://" + strings.TrimSpace(host)
		}
	}
	return strings.TrimRight(strings.ReplaceAll(template, "{slug}", slug), "/")
}
