package notifyme

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Repository provides data access for product notification subscriptions.
type Repository struct {
	db *gorm.DB
}

// NewRepository constructs a Repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Upsert records a pending signup, or finds the pending one already there
// for the same store, product, variant, address and type. A signed-in repeat
// attaches the customer to an earlier guest signup. sub.ID is set either way.
func (r *Repository) Upsert(sub *ProductNotifySubscription) error {
	return r.db.Raw(`
		INSERT INTO product_notify_subscriptions
		       (tenant_id, store_slug, store_id, customer_id, product_id, variant_id, email, notify_type)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (store_id, product_id,
		             COALESCE(variant_id, '00000000-0000-0000-0000-000000000000'::uuid),
		             lower(email), notify_type)
		 WHERE notified_at IS NULL
		DO UPDATE SET customer_id = COALESCE(product_notify_subscriptions.customer_id, EXCLUDED.customer_id)
		RETURNING id`,
		sub.TenantID, sub.StoreSlug, sub.StoreID, sub.CustomerID, sub.ProductID, sub.VariantID, sub.Email, sub.NotifyType,
	).Row().Scan(&sub.ID)
}

// Delete removes a subscription by customer, product, and notify_type.
func (r *Repository) Delete(customerID, productID uuid.UUID, notifyType string) error {
	return r.db.
		Where("customer_id = ? AND product_id = ? AND notify_type = ?",
			customerID, productID, notifyType).
		Delete(&ProductNotifySubscription{}).Error
}

// FindByCustomer returns all subscriptions for a customer in a store.
func (r *Repository) FindByCustomer(customerID uuid.UUID, storeSlug string) ([]ProductNotifySubscription, error) {
	var subs []ProductNotifySubscription
	err := r.db.
		Where("customer_id = ? AND store_slug = ?", customerID, storeSlug).
		Order("created_at DESC").
		Find(&subs).Error
	return subs, err
}

// FindByProduct returns all subscriptions for a product (for sending notifications).
func (r *Repository) FindByProduct(productID uuid.UUID, notifyType string) ([]ProductNotifySubscription, error) {
	var subs []ProductNotifySubscription
	err := r.db.
		Where("product_id = ? AND notify_type = ?", productID, notifyType).
		Find(&subs).Error
	return subs, err
}
