// Package identity is the seam between platform code and the identity
// provider that holds merchant sign-in accounts: Zitadel on GKE
// (*zitadeladmin.StaffProvisioner) and Cognito on AWS (*Cognito), chosen by
// IDENTITY_PROVIDER. Failures are classified into internal/platform/idperr's
// sentinels; password-policy rejections carry the PasswordPolicyRule shape
// internal/platform/zitadeladmin/password_policy.go defines.
package identity

import "context"

// Provider is everything platform code asks of the identity provider.
type Provider interface {
	// ProvisionStaff makes email a sign-in-capable account with password
	// and returns its mark8ly user id. An email that already has an account
	// returns that account's id and leaves its password alone.
	ProvisionStaff(ctx context.Context, email, first, last, password string) (userID string, err error)
	// ResolveUserIDByEmail returns idperr.ErrUserNotFound for an unknown email.
	ResolveUserIDByEmail(ctx context.Context, email string) (string, error)
	// SendPasswordResetCode has the provider email the user a reset code.
	SendPasswordResetCode(ctx context.Context, email string) error
	// ResetPassword redeems that code; a wrong or expired code is
	// idperr.ErrInvalidOobCode.
	ResetPassword(ctx context.Context, email, code, newPassword string) error
	// DeleteAccount is idempotent: an account already gone is success.
	DeleteAccount(ctx context.Context, userID string) error
}
