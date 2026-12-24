package admin

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/shipping"
)

func TestSafeCarrierFailureNamesShippitPickupMismatch(t *testing.T) {
	err := fmt.Errorf("shipping: create shipment: %w", &shipping.ShippitAddressMismatch{Fields: []string{"suburb"}})
	if got := safeCarrierFailure(err); !strings.Contains(got, "not your Shippit pickup address") {
		t.Fatalf("got %q", got)
	}
	rej := fmt.Errorf("x: %w", &shipping.CarrierRejection{Reason: "Insufficient funds."})
	if got := safeCarrierFailure(rej); !strings.Contains(got, "Insufficient funds.") {
		t.Fatalf("got %q", got)
	}
}
