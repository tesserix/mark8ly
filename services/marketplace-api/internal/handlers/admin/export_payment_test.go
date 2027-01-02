package admin

import "context"

// ComputeSetupChecklistForTest exposes computeSetupChecklist to the external
// admin_test integration tests.
var ComputeSetupChecklistForTest = computeSetupChecklist

// RenewSquareRowForTest renews one Square row from a given (possibly stale)
// snapshot, so a test can replay a renewal that raced a reconnect.
func (h *PaymentSettingsHandler) RenewSquareRowForTest(ctx context.Context, row PaymentGatewayConfig) error {
	return h.refreshSquareRow(ctx, row)
}
