package storefront

import (
	"errors"
	"fmt"
	"testing"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

func TestReturnErrorMessage(t *testing.T) {
	v := apperrors.ValidationFailed("items", "personalised items can't be returned through your account")
	if got := returnErrorMessage(fmt.Errorf("wrap: %w", v)); got != "personalised items can't be returned through your account" {
		t.Errorf("validation error shown as %q", got)
	}
	if got := returnErrorMessage(errors.New("pq: deadlock detected")); got != returnFailedMessage {
		t.Errorf("internal error leaked: %q", got)
	}
}
