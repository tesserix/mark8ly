//go:build integration

package coupon_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/coupon"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// AI setup creates codes found in a seller's file paused, so a misread row never goes live on its own.
func TestCreate_PausedCouponIsStoredDisabled(t *testing.T) {
	db := testdb.NewDB(t, "coupons")
	tenant, store := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenant, store)
	svc := coupon.NewService(coupon.ServiceConfig{DB: db, Repo: coupon.NewRepository(), Logger: slog.Default()})
	in := coupon.CreateInput{TenantID: tenant, StoreID: store, Title: "x", Type: "percentage", Value: decimal.NewFromInt(10)}

	in.Code = "LIVE"
	live, err := svc.Create(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, coupon.CouponStatusActive, live.Status)

	in.Code, in.Paused = "HELD", true
	held, err := svc.Create(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, coupon.CouponStatusDisabled, held.Status)
}
