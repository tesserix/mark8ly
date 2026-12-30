package invitation

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
)

// TransferRepository is the data-access interface for ownership transfers.
type TransferRepository interface {
	Create(ctx context.Context, t *OwnershipTransfer) error
	// Active returns the tenant's in-flight transfer, or nil, nil if none.
	Active(ctx context.Context, tenantID string) (*OwnershipTransfer, error)
	ByTokenHash(ctx context.Context, hash string) (*OwnershipTransfer, error)
	// Save writes every field. tx may be nil to use the repository's db.
	Save(ctx context.Context, tx *gorm.DB, t *OwnershipTransfer) error
}

type gormTransferRepository struct{ db *gorm.DB }

// NewTransferRepository constructs a TransferRepository.
func NewTransferRepository(db *gorm.DB) TransferRepository {
	return &gormTransferRepository{db: db}
}

func (r *gormTransferRepository) Create(ctx context.Context, t *OwnershipTransfer) error {
	if err := r.db.WithContext(ctx).Create(t).Error; err != nil {
		if isUniqueViolation(err) {
			return apperrors.Conflict("transfer_active", "an ownership transfer is already in progress")
		}
		return fmt.Errorf("transfer: create: %w", err)
	}
	return nil
}

func (r *gormTransferRepository) Active(ctx context.Context, tenantID string) (*OwnershipTransfer, error) {
	var t OwnershipTransfer
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND status IN ?", tenantID, []string{TransferAwaitingCode, TransferPending}).
		First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("transfer: active: %w", err)
	}
	return &t, nil
}

func (r *gormTransferRepository) ByTokenHash(ctx context.Context, hash string) (*OwnershipTransfer, error) {
	var t OwnershipTransfer
	err := r.db.WithContext(ctx).Where("token_hash = ?", hash).First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NotFound("transfer_not_found", "no ownership transfer matches this link")
	}
	if err != nil {
		return nil, fmt.Errorf("transfer: by token: %w", err)
	}
	return &t, nil
}

func (r *gormTransferRepository) Save(ctx context.Context, tx *gorm.DB, t *OwnershipTransfer) error {
	db := r.db
	if tx != nil {
		db = tx
	}
	if err := db.WithContext(ctx).Save(t).Error; err != nil {
		return fmt.Errorf("transfer: save: %w", err)
	}
	return nil
}
