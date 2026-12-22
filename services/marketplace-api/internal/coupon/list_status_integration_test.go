//go:build integration

package coupon_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/coupon"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// Nothing flips a coupon's stored status to "expired", so the Active and
// Expired filters must read ends_at.
func TestList_StatusFilterHonoursEndsAt(t *testing.T) {
	db := testdb.NewDB(t, "coupons")
	tenant, store := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenant, store)
	past := time.Now().Add(-24 * time.Hour)
	for code, ends := range map[string]*time.Time{"LIVE": nil, "OLD": &past} {
		require.NoError(t, db.Create(&coupon.Coupon{
			TenantID: tenant, StoreID: store, Code: code, Title: code,
			Type: coupon.CouponTypePercentage, Value: decimal.NewFromInt(5),
			Status: coupon.CouponStatusActive, EndsAt: ends,
		}).Error)
	}
	repo := coupon.NewRepository()
	codes := func(status string) []string {
		res, err := repo.List(context.Background(), db, coupon.ListFilter{StoreID: store, TenantID: tenant, Status: status})
		require.NoError(t, err)
		var out []string
		for _, c := range res.Coupons {
			out = append(out, c.Code)
		}
		return out
	}
	require.Equal(t, []string{"LIVE"}, codes("active"))
	require.Equal(t, []string{"OLD"}, codes("expired"))
}
