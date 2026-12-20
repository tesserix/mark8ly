//go:build integration

package promo_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/promo"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// A store holds at most one active discount: two codes that each clear the
// price floor on their own must not stack below it.

func seedDiscount(t *testing.T, db *gorm.DB, code string, months *int) *promo.PromoCode {
	t.Helper()
	pc := &promo.PromoCode{
		Code:              code,
		DiscountType:      ptr(promo.DiscountTypePercentage),
		DiscountValue:     ptr(2000),
		MaxDurationMonths: months,
	}
	require.NoError(t, insertPromoCode(db, pc))
	return pc
}

func stackingInput(code string) promo.ApplyInput {
	in := validateInput()
	in.Code = code
	in.StoreID, in.TenantID, in.SubscriptionID = uuid.New(), uuid.New(), uuid.New()
	return in
}

func TestApplyPromo_SecondDiscountIsRefusedWhileOneIsActive(t *testing.T) {
	db := testdb.NewTx(t)
	seedDiscount(t, db, "FIRSTOFFER20", nil)
	seedDiscount(t, db, "SECONDOFFER20", nil)
	svc := promo.NewService(db, promo.NewRepository(), nil, nil)
	ctx := context.Background()

	in := stackingInput("FIRSTOFFER20")
	_, err := svc.ApplyPromo(ctx, in)
	require.NoError(t, err)

	in.Code = "SECONDOFFER20"
	out, err := svc.ApplyPromo(ctx, in)
	require.True(t, errors.Is(err, promo.ErrInvalidOrExpired), "second discount must be refused, got %v", err)
	require.Equal(t, promo.ValidationRejectReason("discount_already_active"), out.RejectReason)

	_, err = svc.ValidateCode(ctx, in)
	require.True(t, errors.Is(err, promo.ErrInvalidOrExpired), "ValidateCode must agree with ApplyPromo")
}

func TestApplyPromo_SecondDiscountAllowedOnceTheFirstIsGone(t *testing.T) {
	db := testdb.NewTx(t)
	first := seedDiscount(t, db, "FIRSTOFFER20", ptr(1))
	seedDiscount(t, db, "SECONDOFFER20", nil)
	seedDiscount(t, db, "THIRDOFFER20", nil)
	svc := promo.NewService(db, promo.NewRepository(), nil, nil)
	ctx := context.Background()

	// Expired: a 1-month discount redeemed two months ago no longer applies.
	in := stackingInput("FIRSTOFFER20")
	_, err := svc.ApplyPromo(ctx, in)
	require.NoError(t, err)
	require.NoError(t, db.Model(&promo.Redemption{}).Where("promo_code_id = ?", first.ID).
		Update("redeemed_at", time.Now().UTC().AddDate(0, -2, 0)).Error)
	in.Code = "SECONDOFFER20"
	_, err = svc.ApplyPromo(ctx, in)
	require.NoError(t, err, "an expired discount must not block a new one")

	// Cancelled: a removed discount no longer applies.
	require.NoError(t, svc.CancelPromo(ctx, promo.CancelInput{StoreID: in.StoreID, PromoCodeID: mustID(t, db, "SECONDOFFER20")}))
	in.Code = "THIRDOFFER20"
	_, err = svc.ApplyPromo(ctx, in)
	require.NoError(t, err, "a cancelled discount must not block a new one")
}

func TestApplyPromo_TrialCodeIsNotADiscount(t *testing.T) {
	db := testdb.NewTx(t)
	seedDiscount(t, db, "FIRSTOFFER20", nil)
	require.NoError(t, insertPromoCode(db, &promo.PromoCode{Code: "STAYLONGER", TrialExtensionDays: ptr(14)}))
	svc := promo.NewService(db, promo.NewRepository(), nil, nil).WithTrialExtender(&stubExtender{})
	ctx := context.Background()

	sub := trialingSub(time.Now().UTC().Add(10 * 24 * time.Hour))
	in := extensionInput(sub)
	in.Code = "FIRSTOFFER20"
	_, err := svc.ApplyPromo(ctx, in)
	require.NoError(t, err)

	in.Code = "STAYLONGER"
	_, err = svc.ApplyPromo(ctx, in)
	require.NoError(t, err, "a trial-days-only code changes no price, so it does not stack")
}

func mustID(t *testing.T, db *gorm.DB, code string) uuid.UUID {
	t.Helper()
	pc, err := promo.NewRepository().GetByCode(context.Background(), db, code)
	require.NoError(t, err)
	return pc.ID
}
