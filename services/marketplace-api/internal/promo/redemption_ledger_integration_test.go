//go:build integration

package promo_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/promo"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// Removing a promo must not reset the once-per-store / once-per-email ledger:
// the redemption row is the only record that the code was used.

func TestCancelPromo_TrialCodeCannotExtendTwice(t *testing.T) {
	db := testdb.NewTx(t)
	pc := &promo.PromoCode{Code: "STAYLONGER", TrialExtensionDays: ptr(14)}
	require.NoError(t, insertPromoCode(db, pc))

	ext := &stubExtender{}
	svc := promo.NewService(db, promo.NewRepository(), nil, nil).WithTrialExtender(ext)
	sub := trialingSub(time.Now().UTC().Add(10 * 24 * time.Hour))
	in := extensionInput(sub)
	ctx := context.Background()

	_, err := svc.ApplyPromo(ctx, in)
	require.NoError(t, err)
	require.NoError(t, svc.CancelPromo(ctx, promo.CancelInput{
		TenantID: in.TenantID, StoreID: in.StoreID, PromoCodeID: pc.ID,
	}))

	_, err = svc.ApplyPromo(ctx, in)
	require.True(t, errors.Is(err, promo.ErrInvalidOrExpired),
		"re-applying a removed trial code must be refused, got %v", err)
	require.Len(t, ext.calls, 1, "the trial must be extended once, not once per apply")
}

func TestCancelPromo_DiscountCodeCannotBeReappliedByTheSameStore(t *testing.T) {
	db := testdb.NewTx(t)
	pc := &promo.PromoCode{
		Code:          "WINBACK20OFF6MONTHS",
		DiscountType:  ptr(promo.DiscountTypePercentage),
		DiscountValue: ptr(2000),
		MaxPerEmail:   3,
	}
	require.NoError(t, insertPromoCode(db, pc))

	svc := promo.NewService(db, promo.NewRepository(), nil, nil)
	in := validateInput()
	in.StoreID, in.TenantID, in.SubscriptionID = uuid.New(), uuid.New(), uuid.New()
	ctx := context.Background()

	_, err := svc.ApplyPromo(ctx, in)
	require.NoError(t, err)
	require.NoError(t, svc.CancelPromo(ctx, promo.CancelInput{
		TenantID: in.TenantID, StoreID: in.StoreID, PromoCodeID: pc.ID,
	}))

	out, err := svc.ApplyPromo(ctx, in)
	require.True(t, errors.Is(err, promo.ErrInvalidOrExpired),
		"apply -> remove -> apply must be refused, got %v", err)
	require.Equal(t, promo.RejectReasonMaxPerEmail, out.RejectReason)

	var n int64
	require.NoError(t, db.Model(&promo.Redemption{}).Where("promo_code_id = ?", pc.ID).Count(&n).Error)
	require.EqualValues(t, 1, n, "the removed redemption must stay on the ledger")
}
