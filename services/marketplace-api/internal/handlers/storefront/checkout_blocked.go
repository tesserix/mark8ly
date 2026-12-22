package storefront

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// checkoutEmailBlocked reports whether the merchant has blocked this email
// at this store. Checked by email, not only the session, so a blocked
// shopper can't sign out and order as a guest with the same address.
// Fails open on a query error: a database hiccup must not stop every
// checkout at the store.
func checkoutEmailBlocked(ctx context.Context, db *gorm.DB, storeID uuid.UUID, email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	if db == nil || email == "" {
		return false
	}
	var n int64
	if err := db.WithContext(ctx).Table("customer_profiles").
		Where("store_id = ? AND lower(email) = ? AND status = 'blocked'", storeID, email).
		Count(&n).Error; err != nil {
		return false
	}
	return n > 0
}

func respondAccountBlocked(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
		"error":   "account_blocked",
		"message": "This store has suspended your account, so it can't take orders from you. Please contact the store if you think that's a mistake.",
	})
}
