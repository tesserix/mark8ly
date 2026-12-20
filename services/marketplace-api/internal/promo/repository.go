package promo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// Repository is the data-access surface for promo codes and redemptions.
type Repository interface {
	// GetByCode returns the PromoCode for the given code string.
	// Returns apperrors.ErrNotFound when no row matches.
	GetByCode(ctx context.Context, db *gorm.DB, code string) (*PromoCode, error)

	// GetByID returns the PromoCode by primary key.
	GetByID(ctx context.Context, db *gorm.DB, id uuid.UUID) (*PromoCode, error)

	// Create inserts a new PromoCode row.
	Create(ctx context.Context, db *gorm.DB, pc *PromoCode) error

	// CountRedemptions returns the total redemption count for a promo code.
	CountRedemptions(ctx context.Context, db *gorm.DB, promoCodeID uuid.UUID) (int, error)

	// CountRedemptionsByEmail returns the redemption count for (promo_code, email).
	CountRedemptionsByEmail(ctx context.Context, db *gorm.DB, promoCodeID uuid.UUID, email string) (int, error)

	// GetRedemptionByStore returns the active redemption for (promo_code, store).
	GetRedemptionByStore(ctx context.Context, db *gorm.DB, promoCodeID, storeID uuid.UUID) (*Redemption, error)

	// CreateRedemption inserts a redemption row.
	CreateRedemption(ctx context.Context, db *gorm.DB, r *Redemption) error

	// DeleteRedemptionByStore removes the redemption for (promo_code_id, store_id).
	// Only for rolling back an apply that delivered nothing. Returns nil if no
	// row matched (idempotent).
	DeleteRedemptionByStore(ctx context.Context, db *gorm.DB, promoCodeID, storeID uuid.UUID) error

	// CancelRedemptionByStore marks the redemption for (promo_code_id,
	// store_id) cancelled, keeping the row as a use. Used by CancelPromo.
	// Returns nil if no row matched (idempotent).
	CancelRedemptionByStore(ctx context.Context, db *gorm.DB, promoCodeID, storeID uuid.UUID) error

	// HasActiveDiscount reports whether the store holds a discount redemption
	// that is neither cancelled nor past its max_duration_months at now.
	// Trial-extension-only codes are not discounts and never count.
	HasActiveDiscount(ctx context.Context, db *gorm.DB, storeID uuid.UUID, now time.Time) (bool, error)
}

type gormRepository struct{}

// NewRepository constructs a stateless GORM-backed repository.
func NewRepository() Repository { return &gormRepository{} }

func (gormRepository) GetByCode(ctx context.Context, db *gorm.DB, code string) (*PromoCode, error) {
	var pc PromoCode
	if err := db.WithContext(ctx).Where("code = ?", code).First(&pc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NotFound("promo_code")
		}
		return nil, fmt.Errorf("promo: get by code: %w", err)
	}
	return &pc, nil
}

func (gormRepository) GetByID(ctx context.Context, db *gorm.DB, id uuid.UUID) (*PromoCode, error) {
	var pc PromoCode
	if err := db.WithContext(ctx).Where("id = ?", id).First(&pc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NotFound("promo_code")
		}
		return nil, fmt.Errorf("promo: get by id: %w", err)
	}
	return &pc, nil
}

func (gormRepository) Create(ctx context.Context, db *gorm.DB, pc *PromoCode) error {
	if err := db.WithContext(ctx).Create(pc).Error; err != nil {
		return fmt.Errorf("promo: create: %w", err)
	}
	return nil
}

func (gormRepository) CountRedemptions(ctx context.Context, db *gorm.DB, promoCodeID uuid.UUID) (int, error) {
	var count int64
	if err := db.WithContext(ctx).Model(&Redemption{}).
		Where("promo_code_id = ?", promoCodeID).
		Count(&count).Error; err != nil {
		return 0, fmt.Errorf("promo: count redemptions: %w", err)
	}
	return int(count), nil
}

func (gormRepository) CountRedemptionsByEmail(ctx context.Context, db *gorm.DB, promoCodeID uuid.UUID, email string) (int, error) {
	var count int64
	if err := db.WithContext(ctx).Model(&Redemption{}).
		Where("promo_code_id = ? AND email = ?", promoCodeID, email).
		Count(&count).Error; err != nil {
		return 0, fmt.Errorf("promo: count redemptions by email: %w", err)
	}
	return int(count), nil
}

func (gormRepository) GetRedemptionByStore(ctx context.Context, db *gorm.DB, promoCodeID, storeID uuid.UUID) (*Redemption, error) {
	var r Redemption
	if err := db.WithContext(ctx).
		Where("promo_code_id = ? AND store_id = ?", promoCodeID, storeID).
		First(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NotFound("redemption")
		}
		return nil, fmt.Errorf("promo: get redemption by store: %w", err)
	}
	return &r, nil
}

func (gormRepository) CreateRedemption(ctx context.Context, db *gorm.DB, r *Redemption) error {
	if err := db.WithContext(ctx).Create(r).Error; err != nil {
		return fmt.Errorf("promo: create redemption: %w", err)
	}
	return nil
}

func (gormRepository) DeleteRedemptionByStore(ctx context.Context, db *gorm.DB, promoCodeID, storeID uuid.UUID) error {
	if err := db.WithContext(ctx).
		Where("promo_code_id = ? AND store_id = ?", promoCodeID, storeID).
		Delete(&Redemption{}).Error; err != nil {
		return fmt.Errorf("promo: delete redemption: %w", err)
	}
	return nil
}

func (gormRepository) CancelRedemptionByStore(ctx context.Context, db *gorm.DB, promoCodeID, storeID uuid.UUID) error {
	if err := db.WithContext(ctx).Model(&Redemption{}).
		Where("promo_code_id = ? AND store_id = ? AND cancelled_at IS NULL", promoCodeID, storeID).
		Update("cancelled_at", gorm.Expr("now()")).Error; err != nil {
		return fmt.Errorf("promo: cancel redemption: %w", err)
	}
	return nil
}

func (gormRepository) HasActiveDiscount(ctx context.Context, db *gorm.DB, storeID uuid.UUID, now time.Time) (bool, error) {
	var active bool
	if err := db.WithContext(ctx).Raw(`
		SELECT EXISTS (
			SELECT 1 FROM promo_redemptions r
			JOIN promo_codes p ON p.id = r.promo_code_id
			WHERE r.store_id = ? AND r.cancelled_at IS NULL
			  AND p.discount_type IS NOT NULL
			  AND (p.max_duration_months IS NULL
			       OR r.redeemed_at + make_interval(months => p.max_duration_months) > ?)
		)`, storeID, now).Scan(&active).Error; err != nil {
		return false, fmt.Errorf("promo: has active discount: %w", err)
	}
	return active, nil
}
