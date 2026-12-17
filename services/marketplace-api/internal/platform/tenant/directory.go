package tenant

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"

	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
)

// DefaultDirectoryPageSize applies when the caller sends no limit. The
// contract says a missing parameter takes our default and is never an error.
const DefaultDirectoryPageSize = 50

// MaxDirectoryPageSize caps a page. Mirrors the ceiling the marketplace-api
// side applies, so a caller cannot force an unbounded scan here either.
const MaxDirectoryPageSize = 500

// DirectoryFilter narrows the platform-wide tenant directory. Every field is
// optional — this is the platform operator's view, not a caller-scoped one.
type DirectoryFilter struct {
	// Q matches tenants.name, tenants.owner_email, and any of the tenant's
	// stores.slug. Tenants have no slug of their own (see models.go): the
	// URL identity moved to store.slug, and a tenant with multiple stores
	// has multiple slugs.
	Q           string
	Status      string
	CreatedFrom time.Time
	CreatedTo   time.Time
	Page        int
	Limit       int
	// IDs narrows the directory to a specific set of tenant ids, for a
	// batch lookup (#285's trials endpoint resolves tenant names for a page
	// of rows in one call instead of N). A nil or empty slice must add NO
	// clause — see the len() guard in applyDirectoryFilter.
	IDs []string
}

// StoreSummary is the per-store rollup entry on a tenant detail.
type StoreSummary struct {
	ID     string `json:"id"`
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Status string `json:"status"`
	// Country is the store's country_code; feeds the tenant's Countries.
	Country string `gorm:"column:country_code" json:"country_code"`
}

// TenantWithStores is a tenant plus its store rollup.
type TenantWithStores struct {
	Tenant
	Stores []StoreSummary `json:"stores"`
}

// DirectoryResult is a page of tenants plus the unpaginated total.
type DirectoryResult struct {
	Tenants []Tenant
	Total   int64
}

// applyDirectoryFilter builds the WHERE clause shared by the count and the
// page query, so the two can never drift apart.
func applyDirectoryFilter(q *gorm.DB, f DirectoryFilter) *gorm.DB {
	if f.Q != "" {
		like := "%" + f.Q + "%"
		// EXISTS rather than a JOIN: a tenant with two matching stores must
		// appear once, and EXISTS says that directly instead of relying on a
		// DISTINCT that also has to be threaded through the count.
		q = q.Where(
			`tenants.name ILIKE ? OR tenants.owner_email ILIKE ?
			 OR EXISTS (SELECT 1 FROM stores s WHERE s.tenant_id = tenants.id AND s.slug ILIKE ?)`,
			like, like, like,
		)
	}
	if f.Status != "" {
		q = q.Where("tenants.status = ?", f.Status)
	}
	if !f.CreatedFrom.IsZero() {
		q = q.Where("tenants.created_at >= ?", f.CreatedFrom)
	}
	if !f.CreatedTo.IsZero() {
		q = q.Where("tenants.created_at <= ?", f.CreatedTo)
	}
	// The len() guard is the whole safety property: an empty or nil IDs
	// slice must add no clause. Without it, `IN ()` matches nothing, and
	// every unfiltered caller of the directory silently gets zero tenants.
	if len(f.IDs) > 0 {
		q = q.Where("tenants.id IN ?", f.IDs)
	}
	return q
}

func (r *gormRepository) ListDirectory(ctx context.Context, f DirectoryFilter) (DirectoryResult, error) {
	var result DirectoryResult

	countQ := applyDirectoryFilter(r.db.WithContext(ctx).Model(&Tenant{}), f)
	if err := countQ.Count(&result.Total).Error; err != nil {
		return result, fmt.Errorf("tenant directory count: %w", err)
	}

	page := max(f.Page, 1)
	limit := f.Limit
	switch {
	case limit <= 0:
		limit = DefaultDirectoryPageSize
	case limit > MaxDirectoryPageSize:
		limit = MaxDirectoryPageSize
	}

	// Allocate before Find: a nil slice marshals to {} downstream, which
	// defeats a caller's `?? []`.
	result.Tenants = make([]Tenant, 0, limit)

	pageQ := applyDirectoryFilter(r.db.WithContext(ctx).Model(&Tenant{}), f)
	if err := pageQ.
		Order("tenants.created_at DESC").
		Offset((page - 1) * limit).
		Limit(limit).
		Find(&result.Tenants).Error; err != nil {
		return result, fmt.Errorf("tenant directory list: %w", err)
	}

	// One rollup query for the whole page, not one per tenant.
	ids := make([]string, len(result.Tenants))
	byID := make(map[string]*Tenant, len(result.Tenants))
	for i := range result.Tenants {
		t := &result.Tenants[i]
		t.Countries = []string{}
		ids[i], byID[t.ID] = t.ID, t
	}
	if len(ids) == 0 {
		return result, nil
	}
	var rows []struct {
		TenantID  string
		Countries pq.StringArray `gorm:"type:text[]"`
	}
	if err := r.db.WithContext(ctx).
		Table("stores").
		Select("tenant_id, array_agg(DISTINCT country_code::text ORDER BY country_code::text) AS countries").
		Where("tenant_id IN ?", ids).
		Group("tenant_id").
		Scan(&rows).Error; err != nil {
		return result, fmt.Errorf("tenant directory countries: %w", err)
	}
	for _, row := range rows {
		if t := byID[row.TenantID]; t != nil {
			t.Countries = row.Countries
		}
	}
	return result, nil
}

func (r *gormRepository) GetWithStores(ctx context.Context, id string) (*TenantWithStores, error) {
	t, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	out := &TenantWithStores{Tenant: *t, Stores: make([]StoreSummary, 0)}

	// One query for every store, not one per store — #277 asks for the
	// detail "without a round trip per store".
	if err := r.db.WithContext(ctx).
		Table("stores").
		Select("id, slug, name, status, country_code").
		Where("tenant_id = ?", id).
		Order("slug ASC").
		Scan(&out.Stores).Error; err != nil {
		return nil, fmt.Errorf("tenant store rollup: %w", err)
	}
	out.Countries = []string{}
	for _, s := range out.Stores {
		out.Countries = append(out.Countries, s.Country)
	}
	slices.Sort(out.Countries)
	out.Countries = slices.Compact(out.Countries)
	return out, nil
}

// GetByOwnerEmail returns the tenant owned by the given email (#279).
func (r *gormRepository) GetByOwnerEmail(ctx context.Context, email string) (*Tenant, error) {
	// Same normalisation as OwnerEmailExists: the unique index is on
	// lower(owner_email), so anything else silently misses it.
	normalized := strings.ToLower(strings.TrimSpace(email))
	if normalized == "" {
		return nil, apperrors.NotFound("tenant_not_found", "no tenant owns that email")
	}

	var t Tenant
	err := r.db.WithContext(ctx).
		Where("lower(owner_email) = ?", normalized).
		First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NotFound("tenant_not_found", "no tenant owns that email")
	}
	if err != nil {
		return nil, fmt.Errorf("tenant: get by owner email: %w", err)
	}
	return &t, nil
}
