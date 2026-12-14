package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	mpaudit "github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/auth/customer"
	"github.com/mark8ly/marketplace-api/internal/auth/google"
	"github.com/mark8ly/marketplace-api/internal/auth/mobileauth"
	"github.com/mark8ly/marketplace-api/internal/auth/passkey"
	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/signin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/adminhandoff"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/deviceguard"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/emailotp"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/loginotp"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/notify"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usermfa"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usersessions"
	"github.com/mark8ly/marketplace-api/internal/authz"
	authzpg "github.com/mark8ly/marketplace-api/internal/authz/pg"
	"github.com/mark8ly/marketplace-api/internal/handlers/internalsvc"
	"github.com/mark8ly/marketplace-api/internal/platform/identity"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/teamproxy"
	"github.com/mark8ly/marketplace-api/pkg/config"
)

// wiring_auth.go — seller sign-in (AUTH_ROUTES_ENABLED), the port of
// services/auth-bff's cmd/server wiring minus Zitadel, plus the
// Cognito-backed POST /auth/login. Mounted on the admin engine only.

// authRouteDeps is what building the sign-in routes needs from main.
type authRouteDeps struct {
	cfg *config.Config
	db  *sql.DB // the marketplace connection; the tables are in public
	// authz is the configured client (OpenFGA or Postgres roles).
	authz authz.Client
	// tenants picks a tenant for a login that names none; nil under OpenFGA.
	tenants signin.TenantLister
	// password checks email + password; *identity.Cognito in production.
	password signin.Authenticator
	// sellers and shoppers back Google sign-in (GOOGLE_CLIENT_ID set): the
	// seller-pool email lookup and the shopper-pool ensure-account.
	sellers  google.SellerResolver
	shoppers google.ShopperAccounts
	// send delivers sign-in codes and new-device alerts; nil when the
	// platform half (and so its notification sender) is off.
	send notify.SendFunc
	// auditIngest serves POST /internal/audit-events.
	auditIngest http.Handler
	log         *slog.Logger

	// Merchant app sign-in. Built only when both are set; the result is
	// written to mobileOut for main to hand to the mobile admin routes.
	mobilePassword mobileauth.Password
	mobileTenants  mobileauth.Tenants
	mobileOut      *mobileKit
}

// mobileKit is the merchant app's Cognito sign-in: the public auth routes
// and the bearer verifier for the rest of the mobile admin group.
type mobileKit struct {
	Handler  *mobileauth.Handler
	Verifier auth.TokenVerifier
}

// setupAuthRoutes gathers main's pieces into authRouteDeps: the Cognito
// seller pool, the Postgres role lister when roles live there, and the
// audit ingest handler called in-process (no secret: it never leaves this
// process). Under IDENTITY_PROVIDER=cognito with a platform URL it also
// builds the merchant app's sign-in, returned as the *mobileKit (nil
// otherwise).
func setupAuthRoutes(cfg *config.Config, conn *gorm.DB, roles authz.Client, send notify.SendFunc,
	emitter *mpaudit.Emitter, storeRepo stores.Repository, log *slog.Logger) (func(*gin.Engine), *mobileKit, error) {
	db, err := conn.DB()
	if err != nil {
		return nil, nil, err
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background())
	if err != nil {
		return nil, nil, err
	}
	var tenants signin.TenantLister
	if cfg.AuthzBackend == "postgres" {
		tenants = authzpg.New(db)
	}
	ingest := gin.New()
	internalsvc.NewAuditIngestHandler(emitter, storeRepo, log).Register(ingest.Group("/internal"), "")
	cognito := cip.NewFromConfig(awsCfg)
	sellers := identity.NewCognito(cognito, db, cfg.CognitoSellerPoolID, cfg.CognitoSellerClientID)
	var mobile *mobileKit
	var mobileTenants mobileauth.Tenants
	if cfg.IdentityProvider == "cognito" && cfg.PlatformAPIURL != "" {
		mobile = &mobileKit{}
		mobileTenants = teamproxy.NewClient(cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
	}
	mount, err := buildAuthRoutes(authRouteDeps{
		cfg:         cfg,
		db:          db,
		authz:       roles,
		tenants:     tenants,
		password:    sellers,
		sellers:     sellers,
		shoppers:    customer.NewAccounts(cognito, cfg.CognitoShopperPoolID),
		send:        send,
		auditIngest: ingest,
		log:         log,

		mobilePassword: sellers,
		mobileTenants:  mobileTenants,
		mobileOut:      mobile,
	})
	if err != nil {
		return nil, nil, err
	}
	if mobile != nil && mobile.Handler == nil {
		mobile = nil
	}
	return mount, mobile, nil
}

// setupCustomerAuthRoutes builds the storefront's /auth/customer/* on the
// Cognito shoppers pool, gated by the internal secret like auth-bff's were,
// and Google sign-in's start and redeem when GOOGLE_CLIENT_ID is set.
func setupCustomerAuthRoutes(cfg *config.Config, conn *gorm.DB, log *slog.Logger) (func(*gin.Engine), error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background())
	if err != nil {
		return nil, err
	}
	customerAuth := customer.NewHandler(cip.NewFromConfig(awsCfg), cfg.CognitoShopperPoolID, cfg.CognitoShopperClientID, cfg.InternalAuthSecret, log)
	var googleAuth *google.Handler
	if cfg.GoogleClientID != "" {
		db, err := conn.DB()
		if err != nil {
			return nil, err
		}
		if googleAuth, err = newGoogleHandler(cfg, google.Config{Replay: google.NewPostgresReplay(db)}, log); err != nil {
			return nil, err
		}
	}
	return mountCustomerAuth(customerAuth, googleAuth), nil
}

// mountCustomerAuth mounts the storefront engine's sign-in routes; googleAuth
// is nil when Google sign-in is off.
func mountCustomerAuth(customerAuth *customer.Handler, googleAuth *google.Handler) func(*gin.Engine) {
	return func(e *gin.Engine) {
		a := e.Group("/auth")
		customerAuth.Register(a)
		if googleAuth != nil {
			// MODE=both mounts the admin routes on this same engine first.
			if !hasRoute(e, http.MethodPost, "/auth/google/start") {
				googleAuth.RegisterStart(a)
			}
			googleAuth.RegisterRedeem(a)
		}
	}
}

// newGoogleHandler fills in what every Google sign-in handler shares.
func newGoogleHandler(cfg *config.Config, gc google.Config, log *slog.Logger) (*google.Handler, error) {
	gc.Provider = google.NewClient(context.Background(), cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL)
	gc.Key = cfg.SessionEncryptKey
	gc.RedirectURL = cfg.GoogleRedirectURL
	gc.InternalSecret = cfg.InternalAuthSecret
	gc.Logger = log
	return google.NewHandler(gc)
}

func hasRoute(e *gin.Engine, method, path string) bool {
	for _, r := range e.Routes() {
		if r.Method == method && r.Path == path {
			return true
		}
	}
	return false
}

// buildAuthRoutes builds every sign-in handler and returns the function that
// mounts them. Errors are configuration that sign-in cannot run without.
func buildAuthRoutes(d authRouteDeps) (func(*gin.Engine), error) {
	cfg, log := d.cfg, d.log
	sessions, err := session.NewManager(session.Config{
		CookieName: cfg.SessionCookieName,
		Domain:     cfg.SessionCookieDomain,
		// Plain-HTTP localhost drops a Secure cookie.
		Secure:     cfg.Env != "dev",
		EncryptKey: cfg.SessionEncryptKey,
	})
	if err != nil {
		return nil, err
	}
	registry := usersessions.NewRepository(d.db)
	mfaSvc, err := usermfa.NewService(d.db, cfg.SessionEncryptKey)
	if err != nil {
		return nil, err
	}
	auditClient := audit.New(d.auditIngest, log)

	var notifier *notify.Client
	if d.send != nil {
		notifier = notify.New(notify.Config{
			Send:         d.send,
			SupportEmail: cfg.NotificationSupportEmail,
			SecureURL:    cfg.NotificationSecurityURL,
		})
	} else {
		log.Warn("auth: no notification sender (PLATFORM_ENABLED=false) — new-device alerts and email OTP are disabled")
	}
	devices, err := deviceguard.NewService(deviceguard.Config{
		Store:    deviceguard.NewSessionStore(d.db),
		Notifier: notifierOrNil(notifier),
		Logger:   log,
	})
	if err != nil {
		return nil, err
	}

	// Both halves or neither: a gate that cannot mail its code would block
	// every login from a new device.
	var otpIssuer autologin.ChallengeIssuer
	var otpHandler *loginotp.Handler
	var otpGate *loginotp.Gate
	if cfg.EmailOTPPepper != "" && notifier != nil {
		otpSvc, err := emailotp.NewService(emailotp.Config{
			Store:  emailotp.NewPostgresStore(d.db),
			Pepper: cfg.EmailOTPPepper,
		})
		if err != nil {
			return nil, err
		}
		gate := loginotp.NewGate(otpSvc, notifier, emailotp.DefaultTTL)
		otpIssuer = gate
		otpGate = gate
		otpHandler = loginotp.NewHandler(loginotp.Config{
			Gate:     gate,
			Sessions: sessions,
			Registry: registryAdapter{registry},
			Logger:   log,
		})
	} else {
		log.Warn("auth: email OTP disabled — set EMAIL_OTP_PEPPER and PLATFORM_ENABLED to gate unrecognised devices")
	}

	demoEmails := splitCSV(cfg.DemoLoginEmails)
	if len(demoEmails) > 0 {
		log.Warn("auth: demo accounts skip the new-device email OTP", "count", len(demoEmails))
	}
	autologinSvc := autologin.NewService(autologin.Config{
		FGA:        d.authz,
		Sessions:   sessions,
		Registry:   registry,
		MFA:        mfaSvc,
		Devices:    devices,
		EmailOTP:   otpIssuer,
		Audit:      auditClient,
		Logger:     log,
		DemoEmails: demoEmails,
	})

	var providers session.LinkedProvidersResolver
	if methods, ok := d.password.(interface {
		SignInMethods(context.Context, string) (identity.SignInMethods, error)
	}); ok {
		providers = session.LinkedProvidersFunc(func(ctx context.Context, uid string) ([]session.LinkedProvider, error) {
			methods, err := methods.SignInMethods(ctx, uid)
			if err != nil {
				return nil, err
			}
			result := []session.LinkedProvider{}
			if methods.Password {
				result = append(result, session.LinkedProvider{ProviderID: "password"})
			}
			if methods.Google {
				result = append(result, session.LinkedProvider{ProviderID: "google.com", PasswordRemovalPending: methods.PasswordRemovalPending})
			}
			return result, nil
		})
	}
	sessionHandler := session.NewHandler(sessions, d.authz).
		WithRegistry(registry, log).
		WithMFA(mfaSvc).
		WithAudit(auditClient).
		WithLinkedProviders(providers)
	handoff := adminhandoff.NewHandler(adminhandoff.Config{
		HMACKey:  cfg.SessionEncryptKey,
		FGA:      d.authz,
		Sessions: sessions,
		Logger:   log,
		Registry: registry,
	})
	login := signin.NewLoginHandler(signin.LoginConfig{
		Auth:           d.password,
		Complete:       autologinSvc,
		Tenants:        d.tenants,
		InternalSecret: cfg.InternalAuthSecret,
		Logger:         log,
	})
	internalUsers := session.NewInternalUsersHandler(registry, mfaSvc, cfg.InternalAuthSecret, log).
		WithLinkedProviders(providers)
	mintSession := session.NewMintSessionHandler(sessions, cfg.InternalAuthSecret, log)
	mfaHandler := usermfa.NewHandler(mfaSvc, log)
	var googleAuth *google.Handler
	if cfg.GoogleClientID != "" {
		googleAuth, err = newGoogleHandler(cfg, google.Config{
			Sessions: sessions,
			Replay:   google.NewPostgresReplay(d.db),
			Sellers:  d.sellers,
			Tenants:  d.tenants,
			Complete: autologinSvc,
			Shoppers: d.shoppers,
		}, log)
		if err != nil {
			return nil, err
		}
	}

	rpID := cfg.WebAuthnRPID
	if rpID != "" && d.sellers == nil {
		log.Warn("auth: passkeys off — WEBAUTHN_RP_ID is set but there is no seller account check")
		rpID = ""
	}
	passkeyStore := passkey.NewStore(d.db, cfg.CognitoSellerPoolID)
	ceremonies := passkey.NewCeremonies(passkeyStore, cfg.WebAuthnRPID, cfg.WebAuthnAndroidCertSHA256)
	passkeys := passkey.NewHandler(passkey.HandlerConfig{
		RPID:           rpID,
		InternalSecret: cfg.InternalAuthSecret,
		Sessions:       sessions,
		Ceremonies:     ceremonies,
		Store:          passkeyStore,
		Registry:       registry,
		Sellers:        d.sellers,
		Tenants:        d.tenants,
		Complete:       autologinSvc,
		IsDemo:         autologinSvc.IsDemoAccount,
		// A nil *notify.Client answers every send with an error, which the handler logs.
		Notifier: notifier,
		Audit:    auditClient,
		Logger:   log,
	})

	resetPasskeys := &passkey.ResetRemover{
		Store: passkeyStore, Sessions: registry, Pool: cfg.CognitoSellerPoolID, Tenants: d.tenants,
		Emit: func(ev audit.Event) { auditClient.EmitAsync(ev) }, Logger: log,
	}
	if d.mobileOut != nil && d.mobilePassword != nil && d.mobileTenants != nil {
		codec := mobileauth.NewCodec(sessions)
		// The app asks Google for ID tokens addressed to the same web client
		// the admin's Google sign-in uses (GOOGLE_CLIENT_ID), so that one is
		// always accepted; MOBILE_GOOGLE_CLIENT_IDS adds the iOS and Android
		// clients. Google sign-in in the app is off until the app's own
		// clients are listed there.
		var mobileGoogle mobileauth.IDTokenVerifier
		if len(cfg.MobileGoogleClientIDs) > 0 {
			auds := append([]string{}, cfg.MobileGoogleClientIDs...)
			if cfg.GoogleClientID != "" {
				auds = append(auds, cfg.GoogleClientID)
			}
			mobileGoogle = mobileauth.NewGoogleVerifier(context.Background(), auds)
		}
		var otp mobileauth.EmailOTP
		if otpGate != nil {
			otp = otpGate
		}
		d.mobileOut.Handler = mobileauth.New(mobileauth.Config{
			Password: d.mobilePassword,
			Complete: autologinSvc,
			Tenants:  d.mobileTenants,
			EmailOTP: otp,
			MFA:      mfaSvc,
			Registry: registry,
			Passkeys: resetPasskeys,
			Sessions: sessions,
			Codec:    codec,
			Logger:   log,
			Sellers:  d.sellers,
			Google:   mobileGoogle,
			Apple:    mobileauth.NewAppleVerifier(context.Background(), cfg.MobileAppleBundleIDs),
			Passkey: mobileauth.PasskeyConfig{
				RPID:              rpID,
				AndroidCertSHA256: cfg.WebAuthnAndroidCertSHA256,
				Ceremonies:        ceremonies,
				Store:             passkeyStore,
				IsDemo:            autologinSvc.IsDemoAccount,
				Notifier:          notifier,
				Audit:             auditClient,
			},
		})
		d.mobileOut.Verifier = mobileauth.NewVerifier(codec)
	}

	return func(e *gin.Engine) {
		a := e.Group("/auth")
		sessionHandler.Register(a)
		handoff.Register(a)
		login.Register(a)
		if otpHandler != nil {
			otpHandler.Register(a)
		}
		passkeys.Register(a)
		if googleAuth != nil {
			googleAuth.RegisterStart(a)
			googleAuth.RegisterCallback(a)
		}
		api := e.Group("/api/v1", session.RequireInternalAuthForUserHeader(cfg.InternalAuthSecret))
		sessionHandler.RegisterAPI(api)
		mfaHandler.Register(api)
		internal := e.Group("/internal")
		internalUsers.Register(internal)
		mintSession.Register(internal)
	}, nil
}

// notifierOrNil keeps deviceguard's `notifier != nil` check honest: a nil
// *notify.Client in the interface would be a non-nil Notifier.
func notifierOrNil(c *notify.Client) deviceguard.Notifier {
	if c == nil {
		return nil
	}
	return c
}

// registryAdapter bridges the session registry onto loginotp's interface.
type registryAdapter struct{ repo *usersessions.Repository }

func (a registryAdapter) CreateSession(ctx context.Context, p loginotp.CreateParams) (string, error) {
	id, err := a.repo.Create(ctx, usersessions.CreateParams{
		UserID:      p.UserID,
		TenantID:    p.TenantID,
		Device:      p.Device,
		IPAddress:   p.IPAddress,
		UserAgent:   p.UserAgent,
		Fingerprint: p.Fingerprint,
	})
	if err != nil {
		return "", fmt.Errorf("auth: record session: %w", err)
	}
	return id, nil
}

// splitCSV turns a comma-separated value into its trimmed, non-empty parts.
func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
