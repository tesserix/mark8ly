package watermark

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/branding"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// Policy is a store's watermark state for one request. A nil *Policy means
// watermarking is off, and every method is nil-safe.
type Policy struct {
	settings Settings
	mark     Mark
}

// LoadPolicy returns nil, nil when the store has no branding row or has
// watermarking off. Any other read error is returned so the caller fails
// closed rather than serving unwatermarked originals.
func LoadPolicy(ctx context.Context, db *gorm.DB, store *stores.Store) (*Policy, error) {
	storeID, err := uuid.Parse(store.ID)
	if err != nil {
		return nil, err
	}
	b, err := branding.NewRepository().GetByStoreID(ctx, db, storeID)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !b.WatermarkEnabled {
		return nil, nil
	}
	return NewPolicy(b, store.Name), nil
}

// NewPolicy builds the on-state from a non-nil branding row; it ignores WatermarkEnabled.
func NewPolicy(b *branding.StoreBranding, storeName string) *Policy {
	return &Policy{settings: SettingsFrom(b), mark: EffectiveMark(b, storeName)}
}

// MediaURL is the public URL for a product media row. Only images are watermarked.
func (p *Policy) MediaURL(m product.Media) string {
	if p == nil || m.MediaType != "image" {
		return m.URL
	}
	return RoutePath(KindProduct, m.ID, p.VersionFor(m.StorageKey))
}

// MockupURL is the public URL for a personalisation field's mockup image.
func (p *Policy) MockupURL(fieldID, storageKey, mediaBaseURL string) string {
	if p == nil {
		return strings.TrimRight(mediaBaseURL, "/") + "/" + storageKey
	}
	return RoutePath(KindMockup, fieldID, p.VersionFor(storageKey))
}

// Tag folds the watermark settings into a response ETag.
func (p *Policy) Tag() string {
	if p == nil {
		return "off"
	}
	return p.VersionFor("")
}

func (p *Policy) VersionFor(sourceKey string) string {
	if p == nil {
		return ""
	}
	return Version(p.settings, p.mark, sourceKey)
}

// Settings and Mark expose the on-state to the internal source endpoint.
func (p *Policy) Settings() Settings { return p.settings }
func (p *Policy) Mark() Mark         { return p.mark }
