//go:build integration

package storefront

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func TestEasyshipReadsCurrentAdminCategoryAndDimensions(t *testing.T) {
	db := testdb.NewDB(t, append([]string{"product_categories", "categories"}, splitOriginTables...)...)
	store := seedSplitOriginStore(t, db)
	id := seedSplitOriginVariant(t, db, store.TenantID, store.ID)
	lines := []shipping.EasyshipLine{{VariantID: id, Quantity: 1}}
	read := func(mode string) ([]shipping.ParcelItem, error) {
		return shipping.EasyshipParcels(t.Context(), db, store.ID, "USD", mode, 0, lines)
	}
	link := func(slug string) string {
		cat := uuid.NewString()
		require.NoError(t, db.Exec("INSERT INTO categories(id,tenant_id,store_id,name,slug,position,is_active,created_at,updated_at) VALUES (?,?,?,?,?,0,true,now(),now())", cat, store.TenantID, store.ID, slug, slug).Error)
		require.NoError(t, db.Exec("INSERT INTO product_categories(product_id,category_id) SELECT product_id,? FROM product_variants WHERE id=?", cat, id).Error)
		return cat
	}
	link("crafts")
	_, err := read("live")
	require.Error(t, err)
	require.NoError(t, db.Exec("UPDATE product_variants SET length_cm=15,width_cm=10,height_cm=8 WHERE id=?", id).Error)
	live, err := read("live")
	require.NoError(t, err)
	require.Equal(t, "crafts", live[0].EasyshipCategory)
	sandbox, err := read("test")
	require.NoError(t, err)
	require.Equal(t, live, sandbox)
	primary := link("home-decor")
	live, err = read("live")
	require.NoError(t, err)
	require.Equal(t, "home_decor", live[0].EasyshipCategory, "two categories and no primary: declare the default, never guess")
	require.NoError(t, db.Exec("UPDATE products SET primary_category_id=? WHERE id=(SELECT product_id FROM product_variants WHERE id=?)", primary, id).Error)
	live, err = read("live")
	require.NoError(t, err)
	require.Equal(t, "home_decor", live[0].EasyshipCategory)
}

// F199: the seller's chosen Easyship type wins over the category name, and
// an unknown name still quotes in live as the default type.
func TestEasyshipUsesSellerChosenTypeThenDefault(t *testing.T) {
	db := testdb.NewDB(t, append([]string{"product_categories", "categories"}, splitOriginTables...)...)
	store := seedSplitOriginStore(t, db)
	id := seedSplitOriginVariant(t, db, store.TenantID, store.ID)
	require.NoError(t, db.Exec("UPDATE product_variants SET length_cm=10,width_cm=10,height_cm=12 WHERE id=?", id).Error)
	cat := uuid.NewString()
	require.NoError(t, db.Exec("INSERT INTO categories(id,tenant_id,store_id,name,slug,position,is_active,created_at,updated_at) VALUES (?,?,?,'Candles','candles',0,true,now(),now())", cat, store.TenantID, store.ID).Error)
	require.NoError(t, db.Exec("INSERT INTO product_categories(product_id,category_id) SELECT product_id,? FROM product_variants WHERE id=?", cat, id).Error)
	read := func() string {
		items, err := shipping.EasyshipParcels(t.Context(), db, store.ID, "USD", "live", 0, []shipping.EasyshipLine{{VariantID: id, Quantity: 1}})
		require.NoError(t, err)
		return items[0].EasyshipCategory
	}
	require.Equal(t, "home_decor", read())
	require.NoError(t, db.Exec("UPDATE categories SET easyship_category='crafts' WHERE id=?", cat).Error)
	require.Equal(t, "crafts", read())
}
