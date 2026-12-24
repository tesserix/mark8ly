package admin

import (
	"fmt"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/shipping"
)

func TestCarrierFailureCauseLogsShippitTextOnly(t *testing.T) {
	err := fmt.Errorf("shipping: create shipment: %w", fmt.Errorf("shippit: label not ready; retry the existing operation: %w", &shipping.ShippitHTTPError{Status: 404}))
	if got := carrierFailureCause("shippit", err); got != err.Error() {
		t.Fatalf("shippit cause = %q", got)
	}
	other := fmt.Errorf("shipping: create shipment: %w", &shipping.CarrierRejection{Reason: "42 Example St is invalid"})
	if got := carrierFailureCause("shipengine", other); got != "*shipping.CarrierRejection" {
		t.Fatalf("other carriers must log only the kind, got %q", got)
	}
}
