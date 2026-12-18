package server

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"

	"github.com/mark8ly/marketplace-api/internal/platform/auth"
	"github.com/mark8ly/marketplace-api/internal/platform/identity"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/config"
	"github.com/mark8ly/marketplace-api/internal/platform/zitadeladmin"
)

// selectIdentityProvider picks the identity.Provider behind onboarding's and
// invitations' account provisioning and the merchant account deletion:
//
//   - IDENTITY_PROVIDER=cognito: the Cognito seller pool (AWS). db is the
//     platform connection, for public.auth_identities.
//   - zitadel (the default) with ZITADEL_ENABLED: the Zitadel
//     *zitadeladmin.StaffProvisioner — the same provisioner, client and
//     calls as before identity.Provider existed (GKE).
//   - zitadel without ZITADEL_ENABLED (dev machines): a TRUE nil, which
//     onboarding and invitations read as the GIP path and main reads as
//     "merchant teardown route off".
//
// # The typed-nil trap
//
// The return is an INTERFACE. Assigning a nil concrete pointer into one
// produces a NON-NIL interface holding a nil pointer: a caller's
// `if p != nil` guard would pass and the call would panic on a nil receiver
// (for account deletion, AFTER the teardown transaction committed — see
// account_wiring.go's newAccountService doc). Every return below is either a
// non-nil value or an untouched nil interface.
//
// # Fail clearly, never fall back silently
//
// A misconfiguration returns the error and a nil provider; the caller panics,
// like every other startup failure in main.go. Silently wiring nil would
// leave onboarding writing a GIP-shaped tuple and produce merchants who are
// told "We couldn't find a store for this account" after finishing onboarding.
func selectIdentityProvider(cfg *config.Config, db *sql.DB) (identity.Provider, error) {
	if err := cfg.ValidateIdentity(); err != nil {
		return nil, err
	}
	if cfg.IdentityProvider == "cognito" {
		awsCfg, err := awsconfig.LoadDefaultConfig(context.Background())
		if err != nil {
			return nil, err
		}
		return identity.NewCognito(cip.NewFromConfig(awsCfg), db, cfg.CognitoSellerPoolID, cfg.CognitoSellerClientID), nil
	}
	p, err := buildZitadelProvisioner(cfg)
	if err != nil || p == nil {
		// Never `return p, err`: see the typed-nil section.
		return nil, err
	}
	return p, nil
}

// selectPasswordReset picks the provider behind /internal/auth/password-reset/*.
// Zitadel keeps the branded reset-link flow (a *zitadeladmin.Client minting
// oob codes that platform-api emails itself); Cognito uses the email-code
// flow, where Cognito sends the code. At most one return is non-nil; both are
// a TRUE nil when there is no provider (Zitadel disabled), and the caller
// then leaves the endpoints unmounted. See selectIdentityProvider for the
// typed-nil and fail-clearly rules, which apply here too.
func selectPasswordReset(cfg *config.Config, idp identity.Provider) (auth.PasswordResetProvider, auth.CodeResetProvider, error) {
	if cfg.IdentityProvider == "cognito" {
		return nil, idp, nil
	}
	if !cfg.ZitadelEnabled {
		return nil, nil, nil
	}
	if err := cfg.ValidateZitadel(); err != nil {
		return nil, nil, err
	}
	client, err := zitadeladmin.New(zitadeladmin.Config{
		BaseURL: cfg.ZitadelIssuer,
		Token:   cfg.ZitadelLoginClientToken,
		OrgID:   cfg.ZitadelOrgID,
	}, nil)
	if err != nil {
		return nil, nil, err
	}
	return client, nil, nil
}

// buildZitadelProvisioner returns the shared Zitadel provisioner, or a
// nil pointer (and nil error) when Zitadel is not the enabled provider.
// Callers convert that nil pointer into a true nil interface themselves —
// this function must NOT return an interface, or the typed-nil trap
// moves in here where it is harder to see. main.go also uses it directly,
// at its concrete type, for the SSO identity routes, which only Zitadel
// serves (they stay unmounted under Cognito).
func buildZitadelProvisioner(cfg *config.Config) (*zitadeladmin.StaffProvisioner, error) {
	if !cfg.ZitadelEnabled || cfg.IdentityProvider == "cognito" {
		return nil, nil
	}
	if err := cfg.ValidateZitadel(); err != nil {
		return nil, err
	}
	client, err := zitadeladmin.New(zitadeladmin.Config{
		BaseURL: cfg.ZitadelIssuer,
		Token:   cfg.ZitadelLoginClientToken,
		OrgID:   cfg.ZitadelOrgID,
	}, nil)
	if err != nil {
		return nil, err
	}
	return zitadeladmin.NewStaffProvisioner(client, cfg.ZitadelAdminProjectID, []string{cfg.ZitadelStaffRoleKey})
}

// *zitadeladmin.StaffProvisioner is the Zitadel identity.Provider; checked here
// because identity imports zitadeladmin.
var _ identity.Provider = (*zitadeladmin.StaffProvisioner)(nil)

// selectEmailSender picks the notification sender: EMAIL_PROVIDER=ses sends
// through SES with the process's IAM role (AWS), with every keyed provider
// as its per-message fallback; empty keeps the keyed SendGrid/Resend chain
// (GKE), which logs instead when no key is set. Any other value fails the
// boot rather than silently dropping mail.
func selectEmailSender(cfg *config.Config, log *slog.Logger) (notification.Sender, error) {
	keys := map[string]string{
		notification.ProviderSendGrid: cfg.SendGridAPIKey,
		notification.ProviderResend:   cfg.ResendAPIKey,
	}
	switch cfg.EmailProvider {
	case "":
		return notification.NewFromConfig(keys, cfg.EmailPrimaryProvider, log), nil
	case notification.ProviderSES:
		awsCfg, err := awsconfig.LoadDefaultConfig(context.Background())
		if err != nil {
			return nil, err
		}
		return notification.NewFromConfig(keys, "", log, notification.NewSESSender(sesv2.NewFromConfig(awsCfg))), nil
	default:
		return nil, fmt.Errorf("EMAIL_PROVIDER must be empty or %q, got %q", notification.ProviderSES, cfg.EmailProvider)
	}
}
