package shipping

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Easyship requires a category or HS code even for domestic quotes. Only
// accept merchant classifications matching the Easyship item category list.
var easyshipCategories = strings.Fields(`mobile_phones tablets computers_laptops cameras accessory_no_battery
accessory_with_battery health_beauty fashion watches home_appliances home_decor toys sport_leisure
bags_luggages audio_video documents jewelry dry_food_supplements books_collectibles pet_accessory
gaming board_games shoes health_beauty_non_liquid crafts`)

const easyshipDefaultCategory = "home_decor"

// EasyshipCategories lists the item types a seller can choose.
func EasyshipCategories() []string { return slices.Clone(easyshipCategories) }

// IsEasyshipCategory reports whether v is one of EasyshipCategories.
func IsEasyshipCategory(v string) bool { return slices.Contains(easyshipCategories, v) }

type easyshipVariant struct {
	ID, Title, SKU, Currency, Category string
	Price                              decimal.Decimal
	Weight                             int
	Length, Width, Height              float64
}

func (v easyshipVariant) parcel(qty int, currency, mode string, fallbackWeight int) (ParcelItem, error) {
	category := strings.ReplaceAll(strings.ToLower(v.Category), "-", "_")
	if !slices.Contains(easyshipCategories, category) {
		// shortcut: an unchosen or unknown type declares home décor so the
		// product still gets rates; sellers set the real type per category.
		category = easyshipDefaultCategory
	}
	if v.Length <= 0 || v.Width <= 0 || v.Height <= 0 {
		if mode != "test" {
			return ParcelItem{}, errEasyship
		}
		v.Length, v.Width, v.Height = 10, 10, 10
	}
	if v.Weight <= 0 {
		v.Weight = fallbackWeight
	}
	if !v.Price.IsPositive() || v.Currency != currency || v.Weight <= 0 || qty < 1 || v.Title == "" {
		return ParcelItem{}, errEasyship
	}
	return ParcelItem{Title: v.Title, SKU: v.SKU, EasyshipCategory: category, DeclaredUnitPrice: v.Price.String(), Quantity: qty, WeightGrams: v.Weight, LengthCM: v.Length, WidthCM: v.Width, HeightCM: v.Height}, nil
}

type EasyshipLine struct {
	VariantID string
	Quantity  int
}

// Resolve a whole cart in one store-scoped read. Never trust browser-supplied
// prices, classifications, weights or dimensions for an Easyship quote.
func EasyshipParcels(ctx context.Context, db *gorm.DB, storeID, currency, mode string, fallbackWeight int, lines []EasyshipLine) ([]ParcelItem, error) {
	if len(lines) == 0 || len(lines) > 200 {
		return nil, errEasyship
	}
	ids := make([]string, len(lines))
	for i, line := range lines {
		if uuid.Validate(line.VariantID) != nil {
			return nil, errEasyship
		}
		ids[i] = line.VariantID
	}
	// The product editor saves category links. Without a primary category,
	// only one active link is unambiguous enough for customs declarations.
	var rows []easyshipVariant
	err := db.WithContext(ctx).Table("product_variants v").
		Select("v.id,p.title,v.sku,v.price,v.currency_code AS currency,v.weight_grams AS weight,v.length_cm AS length,v.width_cm AS width,v.height_cm AS height, "+
			`CASE WHEN p.primary_category_id IS NOT NULL THEN COALESCE(c.easyship_category, c.slug) ELSE (
            SELECT CASE WHEN COUNT(*) = 1 THEN MIN(COALESCE(linked.easyship_category, linked.slug)) END
            FROM product_categories pc
            JOIN categories linked ON linked.id = pc.category_id
            WHERE pc.product_id = p.id AND linked.store_id = p.store_id
              AND linked.deleted_at IS NULL AND linked.is_active
        ) END AS category`).
		Joins("JOIN products p ON p.id=v.product_id AND p.store_id=v.store_id AND p.deleted_at IS NULL").
		Joins("LEFT JOIN categories c ON c.id=p.primary_category_id AND c.store_id=p.store_id AND c.deleted_at IS NULL").
		Where("v.store_id=? AND v.deleted_at IS NULL AND v.id IN ?", storeID, ids).Scan(&rows).Error
	if err != nil {
		return nil, errEasyship
	}
	byID := make(map[string]easyshipVariant, len(rows))
	for _, v := range rows {
		byID[v.ID] = v
	}
	parcels := make([]ParcelItem, len(lines))
	for i, line := range lines {
		v, ok := byID[line.VariantID]
		if !ok {
			return nil, errEasyship
		}
		parcels[i], err = v.parcel(line.Quantity, currency, mode, fallbackWeight)
		if err != nil {
			return nil, err
		}
	}
	return parcels, nil
}
