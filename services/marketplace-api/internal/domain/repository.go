package domain

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// Repository is the data-access surface for custom domains.
type Repository interface {
	// List returns all custom domains for a store.
	List(ctx context.Context, db *gorm.DB, storeID uuid.UUID) ([]CustomDomain, error)

	// GetByID returns a single custom domain by primary key, scoped to store.
	GetByID(ctx context.Context, db *gorm.DB, storeID, id uuid.UUID) (*CustomDomain, error)

	// Create inserts a new custom domain row.
	Create(ctx context.Context, db *gorm.DB, d *CustomDomain) error

	// Update saves all fields on a custom domain.
	Update(ctx context.Context, db *gorm.DB, d *CustomDomain) error

	// Delete removes a custom domain row.
	Delete(ctx context.Context, db *gorm.DB, storeID, id uuid.UUID) error

	// ListByStatus returns all domains with a given status (across all stores).
	ListByStatus(ctx context.Context, db *gorm.DB, status DomainStatus) ([]CustomDomain, error)

	ListNeedingSetup(ctx context.Context, db *gorm.DB, cnameTarget string, limit int) ([]CustomDomain, error)

	// GetByDomain looks up a verified custom domain by its FQDN.
	GetByDomain(ctx context.Context, db *gorm.DB, domain string) (*CustomDomain, error)
}

type gormRepository struct{}

// NewRepository constructs a stateless GORM-backed repository.
func NewRepository() Repository { return &gormRepository{} }

func (gormRepository) List(ctx context.Context, db *gorm.DB, storeID uuid.UUID) ([]CustomDomain, error) {
	var domains []CustomDomain
	if err := db.WithContext(ctx).Where("store_id = ?", storeID).Order("created_at DESC").Find(&domains).Error; err != nil {
		return nil, fmt.Errorf("domain list: %w", err)
	}
	return domains, nil
}

func (gormRepository) GetByID(ctx context.Context, db *gorm.DB, storeID, id uuid.UUID) (*CustomDomain, error) {
	var d CustomDomain
	if err := db.WithContext(ctx).Where("store_id = ? AND id = ?", storeID, id).First(&d).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperrors.NotFound("custom domain")
		}
		return nil, fmt.Errorf("domain get by id: %w", err)
	}
	return &d, nil
}

func (gormRepository) Create(ctx context.Context, db *gorm.DB, d *CustomDomain) error {
	if err := db.WithContext(ctx).Create(d).Error; err != nil {
		// Translate unique constraint violations to a friendly error so
		// the admin UI can show "already exists" instead of a raw 500.
		if strings.Contains(err.Error(), "custom_domains_domain_key") ||
			strings.Contains(err.Error(), "SQLSTATE 23505") {
			return apperrors.ValidationFailed("domain", "this domain is already connected to a store")
		}
		return fmt.Errorf("domain create: %w", err)
	}
	return nil
}

func (gormRepository) Update(ctx context.Context, db *gorm.DB, d *CustomDomain) error {
	query := db.WithContext(ctx).Model(&CustomDomain{}).Where("id = ? AND store_id = ? AND tenant_id = ?", d.ID, d.StoreID, d.TenantID).Select("*")
	omitted := []string{"ID", "CreatedAt"}
	// Credentials are written on creation only; stale setup retries cannot restore a discarded token.
	if d.CFAPITokenRef != "" {
		omitted = append(omitted, "CFAPITokenRef")
	}
	result := query.Omit(omitted...).Updates(d)
	if result.Error != nil {
		return fmt.Errorf("domain update: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return apperrors.NotFound("custom domain")
	}
	return nil
}

func (gormRepository) Delete(ctx context.Context, db *gorm.DB, storeID, id uuid.UUID) error {
	res := db.WithContext(ctx).Where("store_id = ? AND id = ?", storeID, id).Delete(&CustomDomain{})
	if res.Error != nil {
		return fmt.Errorf("domain delete: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperrors.NotFound("custom domain")
	}
	return nil
}

func (gormRepository) ListByStatus(ctx context.Context, db *gorm.DB, status DomainStatus) ([]CustomDomain, error) {
	var domains []CustomDomain
	if err := db.WithContext(ctx).Where("status = ?", status).Find(&domains).Error; err != nil {
		return nil, fmt.Errorf("domain list by status: %w", err)
	}
	return domains, nil
}

func (gormRepository) GetByDomain(ctx context.Context, db *gorm.DB, domainName string) (*CustomDomain, error) {
	var d CustomDomain
	if err := db.WithContext(ctx).Where("domain = ? AND status = ?", domainName, DomainStatusActive).First(&d).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperrors.NotFound("custom domain")
		}
		return nil, fmt.Errorf("domain get by domain: %w", err)
	}
	return &d, nil
}

func (gormRepository) ListNeedingSetup(ctx context.Context, db *gorm.DB, cnameTarget string, limit int) ([]CustomDomain, error) {
	if limit < 1 || limit > 100 {
		limit = 100
	}
	var domains []CustomDomain
	err := db.WithContext(ctx).Where("cname_target = ?", cnameTarget).Where("status IN ? OR (status = ? AND (ssl_status <> ? OR cf_api_token_encrypted <> ''))", []DomainStatus{DomainStatusPending, DomainStatusVerifying, DomainStatusError}, DomainStatusActive, SSLStatusActive).Order("updated_at ASC").Limit(limit).Find(&domains).Error
	if err != nil {
		return nil, fmt.Errorf("domains needing setup: %w", err)
	}
	return domains, nil
}
