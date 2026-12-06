package zitadeladmin

import (
	"context"
	"errors"
)

// The methods below complete identity.Provider on *StaffProvisioner, which
// already has ProvisionStaff and ResolveUserIDByEmail. (identity imports this
// package, so the compile-time check lives in internal/platform/server.)

// ErrCodeResetUnsupported is returned by the email-code reset methods. Zitadel
// resets passwords through the branded link flow instead
// (Client.SendPasswordResetOobCode / Client.ResetPassword), which
// internal/platform/auth selects for IDENTITY_PROVIDER=zitadel; asking Zitadel
// to email a code itself would send its own unbranded mail.
var ErrCodeResetUnsupported = errors.New("zitadeladmin: email-code password reset is not supported; use the reset-link flow")

// DeleteAccount deletes the Zitadel user; see Client.DeleteAccount.
func (p *StaffProvisioner) DeleteAccount(ctx context.Context, userID string) error {
	return p.client.DeleteAccount(ctx, userID)
}

// SendPasswordResetCode always returns ErrCodeResetUnsupported.
func (p *StaffProvisioner) SendPasswordResetCode(context.Context, string) error {
	return ErrCodeResetUnsupported
}

// ResetPassword always returns ErrCodeResetUnsupported.
func (p *StaffProvisioner) ResetPassword(context.Context, string, string, string) error {
	return ErrCodeResetUnsupported
}
