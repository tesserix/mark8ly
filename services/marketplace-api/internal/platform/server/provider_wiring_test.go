package server

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/platform/identity"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/config"
	"github.com/mark8ly/marketplace-api/internal/platform/zitadeladmin"
)

// zitadelStaffConfig is a fully configured, Zitadel-enabled config.
func zitadelStaffConfig() *config.Config {
	return &config.Config{
		ZitadelEnabled:          true,
		ZitadelIssuer:           "https://login.mark8ly.zitadel.cloud",
		ZitadelLoginClientToken: "pat",
		ZitadelOrgID:            "339070697432875523",
		ZitadelAdminProjectID:   "389070376568619523",
		ZitadelStaffRoleKey:     "mark8ly.staff",
	}
}

func cognitoConfig() *config.Config {
	return &config.Config{
		IdentityProvider:      "cognito",
		CognitoSellerPoolID:   "ap-south-1_pool",
		CognitoSellerClientID: "client",
	}
}

// --- selectIdentityProvider: provisioning and account deletion ---------

// TestSelectIdentityProvider_ZitadelDisabled_StaysGenuinelyNil pins the GIP
// path: onboarding and invitations must receive a truly nil provisioner, and
// the merchant teardown route must stay off. A non-nil interface wrapping a
// nil pointer would flip onboarding.Complete and invitation.Accept onto the
// Zitadel branch and panic on first use, and let account.Service call
// DeleteAccount on a nil receiver AFTER the teardown transaction committed.
func TestSelectIdentityProvider_ZitadelDisabled_StaysGenuinelyNil(t *testing.T) {
	p, err := selectIdentityProvider(&config.Config{ZitadelEnabled: false}, nil)
	if err != nil {
		t.Fatalf("selectIdentityProvider() error = %v, want nil", err)
	}
	if p != nil {
		t.Fatal("provider must be a genuinely nil interface when Zitadel is disabled")
	}
}

// TestSelectIdentityProvider_Zitadel_BuildsStaffProvisioner pins that GKE
// keeps the same provisioner for the merchant, invited teammates and account
// deletion. The mark8ly-admin project has exactly one role and the grant only
// gates access to the project; the owner/staff distinction lives in FGA.
func TestSelectIdentityProvider_Zitadel_BuildsStaffProvisioner(t *testing.T) {
	p, err := selectIdentityProvider(zitadelStaffConfig(), nil)
	if err != nil {
		t.Fatalf("selectIdentityProvider() error = %v, want nil", err)
	}
	if _, ok := p.(*zitadeladmin.StaffProvisioner); !ok {
		t.Fatalf("provider = %T, want *zitadeladmin.StaffProvisioner", p)
	}
}

// TestSelectIdentityProvider_MissingProjectID_FailsClearly pins that a
// misconfigured deployment fails startup rather than provisioning accounts
// that hold no grant on the admin project and therefore cannot sign in.
func TestSelectIdentityProvider_MissingProjectID_FailsClearly(t *testing.T) {
	cfg := zitadelStaffConfig()
	cfg.ZitadelAdminProjectID = ""

	p, err := selectIdentityProvider(cfg, nil)
	if !errors.Is(err, config.ErrZitadelNotConfigured) {
		t.Fatalf("err = %v, want it to wrap config.ErrZitadelNotConfigured", err)
	}
	if !strings.Contains(err.Error(), "ZITADEL_ADMIN_PROJECT_ID") {
		t.Errorf("err = %q, want it to name ZITADEL_ADMIN_PROJECT_ID", err.Error())
	}
	if p != nil {
		t.Fatal("provider must be nil on misconfiguration")
	}
}

func TestSelectIdentityProvider_Cognito(t *testing.T) {
	p, err := selectIdentityProvider(cognitoConfig(), nil)
	if err != nil {
		t.Fatalf("selectIdentityProvider() error = %v, want nil", err)
	}
	if _, ok := p.(*identity.Cognito); !ok {
		t.Fatalf("provider = %T, want *identity.Cognito", p)
	}
	// Zitadel settings left over in the environment do not bring the
	// Zitadel-only SSO routes back.
	cfg := zitadelStaffConfig()
	cfg.IdentityProvider, cfg.CognitoSellerPoolID, cfg.CognitoSellerClientID = "cognito", "pool", "client"
	if z, err := buildZitadelProvisioner(cfg); z != nil || err != nil {
		t.Fatalf("buildZitadelProvisioner under cognito = %v, %v; want nil, nil", z, err)
	}
}

func TestSelectIdentityProvider_CognitoMissingPool_FailsClearly(t *testing.T) {
	cfg := cognitoConfig()
	cfg.CognitoSellerPoolID = ""
	p, err := selectIdentityProvider(cfg, nil)
	if !errors.Is(err, config.ErrIdentityProviderInvalid) || !strings.Contains(err.Error(), "COGNITO_SELLER_POOL_ID") {
		t.Fatalf("err = %v, want ErrIdentityProviderInvalid naming COGNITO_SELLER_POOL_ID", err)
	}
	if p != nil {
		t.Fatal("provider must be nil on misconfiguration")
	}
	if _, err := selectIdentityProvider(&config.Config{IdentityProvider: "okta"}, nil); !errors.Is(err, config.ErrIdentityProviderInvalid) {
		t.Fatalf("unknown provider: err = %v", err)
	}
}

// --- selectPasswordReset: which flow backs /internal/auth/password-reset ----

// TestSelectPasswordReset_ZitadelDisabled_NoProvider pins that both returns
// are a GENUINELY nil interface, which main reads as "leave the endpoints
// unmounted".
func TestSelectPasswordReset_ZitadelDisabled_NoProvider(t *testing.T) {
	link, codes, err := selectPasswordReset(&config.Config{ZitadelEnabled: false}, nil)
	if err != nil || link != nil || codes != nil {
		t.Fatalf("got %v, %v, %v; want all nil", link, codes, err)
	}
}

// TestSelectPasswordReset_Zitadel_KeepsLinkFlow pins that GKE keeps the
// branded reset-link flow on a *zitadeladmin.Client.
func TestSelectPasswordReset_Zitadel_KeepsLinkFlow(t *testing.T) {
	cfg := zitadelStaffConfig()
	idp, err := selectIdentityProvider(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	link, codes, err := selectPasswordReset(cfg, idp)
	if err != nil {
		t.Fatalf("selectPasswordReset() error = %v", err)
	}
	if _, ok := link.(*zitadeladmin.Client); !ok {
		t.Fatalf("link provider = %T, want *zitadeladmin.Client", link)
	}
	if codes != nil {
		t.Fatalf("code provider = %T, want nil on Zitadel", codes)
	}
}

// TestSelectPasswordReset_ZitadelMisconfigured_FailsClearly pins that a
// misconfigured Zitadel refuses with config.ErrZitadelNotConfigured and no
// provider, never a silent fallback.
func TestSelectPasswordReset_ZitadelMisconfigured_FailsClearly(t *testing.T) {
	link, codes, err := selectPasswordReset(&config.Config{ZitadelEnabled: true}, nil)
	if !errors.Is(err, config.ErrZitadelNotConfigured) {
		t.Fatalf("err = %v, want it to wrap config.ErrZitadelNotConfigured", err)
	}
	if link != nil || codes != nil {
		t.Fatal("providers must be nil on misconfiguration")
	}
}

func TestSelectPasswordReset_Cognito_UsesCodeFlow(t *testing.T) {
	idp, err := selectIdentityProvider(cognitoConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	link, codes, err := selectPasswordReset(cognitoConfig(), idp)
	if err != nil || link != nil {
		t.Fatalf("got link %v, err %v; want nil, nil", link, err)
	}
	if _, ok := codes.(*identity.Cognito); !ok {
		t.Fatalf("code provider = %T, want *identity.Cognito", codes)
	}
}

// --- selectEmailSender ---------------------------------------------------

func TestSelectEmailSender(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Setenv("AWS_REGION", "ap-south-1")
	if s, err := selectEmailSender(&config.Config{EmailProvider: "ses"}, log); err != nil {
		t.Fatalf("ses: %v", err)
	} else if _, ok := s.(*notification.SESSender); !ok {
		t.Errorf("ses gave %T, want *notification.SESSender", s)
	}
	// SES first, the Resend key as its per-message fallback.
	if s, err := selectEmailSender(&config.Config{EmailProvider: "ses", ResendAPIKey: "re"}, log); err != nil {
		t.Fatalf("ses+resend: %v", err)
	} else if _, ok := s.(*notification.FallbackSender); !ok {
		t.Errorf("ses with a resend key gave %T, want *notification.FallbackSender", s)
	}
	// Empty keeps the keyed chain; with no keys that is the log sender (GKE dev).
	if s, err := selectEmailSender(&config.Config{}, log); err != nil {
		t.Fatalf("default: %v", err)
	} else if _, ok := s.(*notification.SESSender); ok {
		t.Error("empty EMAIL_PROVIDER must not select SES")
	}
	if _, err := selectEmailSender(&config.Config{EmailProvider: "sess"}, log); err == nil || !strings.Contains(err.Error(), "EMAIL_PROVIDER") {
		t.Errorf("unknown provider: err = %v, want an EMAIL_PROVIDER error", err)
	}
}
