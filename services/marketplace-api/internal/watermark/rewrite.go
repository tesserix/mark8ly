package watermark

import (
	"context"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/product"
)

// OriginalsForRoutes turns product route URLs back into the media's original
// URL, so an order stores the clean file rather than a render address. A
// route URL naming media outside storeID, or any non-product route (e.g. a
// mockup), becomes nil: a relative route is never stored. Results are written
// into urls; callers copy them back to their fields.
func OriginalsForRoutes(ctx context.Context, db *gorm.DB, storeID string, urls []*string) error {
	idAt := map[int]string{}
	var ids []string
	for i, u := range urls {
		if u == nil {
			continue
		}
		kind, id, _, ok := ParseRoutePath(*u)
		if !ok {
			continue
		}
		if kind != KindProduct {
			urls[i] = nil
			continue
		}
		idAt[i] = id
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	var rows []struct{ ID, URL string }
	if err := db.WithContext(ctx).Raw(
		`SELECT pm.id, pm.url FROM product_media pm JOIN products pr ON pr.id = pm.product_id
		 WHERE pr.store_id = ? AND pm.id IN ?`, storeID, ids).Scan(&rows).Error; err != nil {
		return err
	}
	byID := make(map[string]string, len(rows))
	for _, r := range rows {
		byID[r.ID] = r.URL
	}
	for i, id := range idAt {
		if orig, ok := byID[id]; ok {
			urls[i] = &orig
		} else {
			urls[i] = nil
		}
	}
	return nil
}

// RewriteOriginals turns stored original URLs into what the buyer may see.
// With p nil (watermarking off) it does nothing. An unmatched URL becomes nil:
// an old snapshot of a recropped or deleted photo is still a clean file.
// Results are written into urls; callers copy them back to their fields.
func RewriteOriginals(ctx context.Context, db *gorm.DB, p *Policy, storeID string, urls []*string) error {
	if p == nil {
		return nil
	}
	var want []string
	for _, u := range urls {
		if u != nil {
			want = append(want, *u)
		}
	}
	if len(want) == 0 {
		return nil
	}
	var rows []product.Media
	if err := db.WithContext(ctx).Raw(
		`SELECT pm.id, pm.url, pm.storage_key, pm.media_type FROM product_media pm
		 JOIN products pr ON pr.id = pm.product_id WHERE pr.store_id = ? AND pm.url IN ?`,
		storeID, want).Scan(&rows).Error; err != nil {
		return err
	}
	byURL := make(map[string]product.Media, len(rows))
	for _, r := range rows {
		byURL[r.URL] = r
	}
	for i, u := range urls {
		if u == nil {
			continue
		}
		if m, ok := byURL[*u]; ok {
			out := p.MediaURL(m)
			urls[i] = &out
		} else {
			urls[i] = nil
		}
	}
	return nil
}
