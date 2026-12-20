package promo_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/promo"
)

// The save offer is for the cancel flow only. Typed into apply-promo (or any
// other caller) it must be refused, whatever its case.
func TestSaveOfferCode_RefusedOutsideTheCancelFlow(t *testing.T) {
	for _, code := range []string{"SAVEOFFER20OFF3MONTHS", "saveoffer20off3months", " SaveOffer20Off3Months "} {
		row := winBackRow()
		row.Code = "SAVEOFFER20OFF3MONTHS"
		repo := &stubRepo{code: row}
		svc := promo.NewService(nil, repo, nil, nil)
		in := validateInput()
		in.Code = code

		if _, err := svc.ApplyPromo(context.Background(), in); !errors.Is(err, promo.ErrInvalidOrExpired) {
			t.Errorf("ApplyPromo(%q) err = %v, want ErrInvalidOrExpired", code, err)
		}
		if _, err := svc.ValidateCode(context.Background(), in); !errors.Is(err, promo.ErrInvalidOrExpired) {
			t.Errorf("ValidateCode(%q) err = %v, want ErrInvalidOrExpired", code, err)
		}
		if repo.writeCalls != 0 {
			t.Errorf("%q: wrote %d rows for a refused code", code, repo.writeCalls)
		}
	}
}
