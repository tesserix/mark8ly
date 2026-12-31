// Package server wires the platform domains (signup, tenants, stores, staff, account
// teardown) that used to run as the separate platform-api service. marketplace-api calls
// Setup at boot and serves the returned handler under /platform.
//
// It does NOT run migrations. On startup it asserts that the DB is at the
// expected schema version and refuses to start otherwise. This is the safety
// net that ensures the API never runs against a wrong schema.
//
// Domain wiring lives here. Each domain owns its handler/service/repo trio
// and registers routes onto the /api/v1 group. The outbox drainer is started
// last so it can process any events written by handlers.
package server

import (
	"context"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"
	// Embed the IANA tzdata so time.LoadLocation works in scratch / slim
	// Alpine images that don't ship /usr/share/zoneinfo. Used by the store
	// timezone validator in PATCH /internal/stores/:id.
	_ "time/tzdata"

	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/auth/passkey"
	signinaudit "github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usersessions"
	authzpg "github.com/mark8ly/marketplace-api/internal/authz/pg"
	platformapi "github.com/mark8ly/marketplace-api/internal/platform"
	"github.com/mark8ly/marketplace-api/internal/platform/account"
	"github.com/mark8ly/marketplace-api/internal/platform/audit"
	"github.com/mark8ly/marketplace-api/internal/platform/auth"
	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/emailtemplates"
	"github.com/mark8ly/marketplace-api/internal/platform/estate"
	"github.com/mark8ly/marketplace-api/internal/platform/estateuser"
	"github.com/mark8ly/marketplace-api/internal/platform/invitation"
	"github.com/mark8ly/marketplace-api/internal/platform/location"
	"github.com/mark8ly/marketplace-api/internal/platform/marketplaceapi"
	"github.com/mark8ly/platformauth"

	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/maintenance"
	"github.com/mark8ly/marketplace-api/internal/plangate"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	"github.com/mark8ly/marketplace-api/internal/platform/onboarding"
	"github.com/mark8ly/marketplace-api/internal/platform/outbox"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/config"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/db"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/httpserver"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/logger"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/migrate"
	"github.com/mark8ly/marketplace-api/internal/platform/platformadmin"
	"github.com/mark8ly/marketplace-api/internal/platform/routes"
	"github.com/mark8ly/marketplace-api/internal/platform/store"
	"github.com/mark8ly/marketplace-api/internal/platform/tenant"
	testhelper "github.com/mark8ly/marketplace-api/internal/platform/test"
	"github.com/mark8ly/marketplace-api/internal/platform/testimonial"
	"github.com/mark8ly/marketplace-api/internal/platform/verification"
	"github.com/mark8ly/marketplace-api/internal/subscription"
)

// Schema holds the platform tables inside the marketplace database. Several of their names
// (stores, outbox_events, idempotency_keys, email_templates, ...) also exist in public.
const Schema = "platform"

// WithSearchPath points a Postgres URL at the platform schema.
func WithSearchPath(dbURL string) (string, error) {
	u, err := url.Parse(dbURL)
	if err != nil {
		return "", fmt.Errorf("platform: parse database url: %w", err)
	}
	q := u.Query()
	q.Set("search_path", Schema)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Setup builds the platform handler and returns it with a function that starts the outbox
// drainer (call it only where RUN_WORKERS is true) and the notification sender's Send, for
// in-process callers (seller sign-in codes and new-device alerts). It reads the platform settings from the
// environment as platform-api did; DATABASE_URL is the marketplace database, used with the
// platform schema. Startup failures exit, as they did in the standalone service.
func Setup(maint *maintenance.Reader) (http.Handler, func(context.Context), func(ctx context.Context, key, to string, vars any) error, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, nil, err
	}
	if cfg.DatabaseURL, err = WithSearchPath(cfg.DatabaseURL); err != nil {
		return nil, nil, nil, err
	}
	log := logger.New(cfg.Env).With("component", "platform")
	platformIAM, err := platformauth.IAMAuthFromEnv(context.Background())
	if err != nil {
		return nil, nil, nil, err
	}
	// Inboxes show "Mark8ly" rather than the bare no-reply address.
	emailFrom := (&mail.Address{Name: "Mark8ly", Address: cfg.EmailFrom}).String()

	const serviceName = "mark8ly-platform"

	// Verify schema version. Refuse to start on mismatch.
	mig, err := migrate.New(platformapi.MigrationsFS, "migrations", cfg.DatabaseURL)
	if err != nil {
		log.Error("migrate init", "err", err)
		panic(err)
	}
	if err := mig.AssertVersion(platformapi.ExpectedSchemaVersion); err != nil {
		log.Error("schema version mismatch — run migrations first", "err", err)
		panic(err)
	}

	// Open DB.
	conn, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		log.Error("db open", "err", err)
		panic(err)
	}

	// ─── Notification sender ────────────────────────────────────────────
	// EMAIL_PRIMARY_PROVIDER orders the provider chain; every other
	// configured provider is an always-on per-message fallback, so a
	// provider outage degrades to a provider switch instead of dropped
	// mail. In dev with no keys, emails log to stdout (so devs can grab
	// the OTP for testing). New providers plug in here: add the key to
	// this map after registering the adapter in internal/notification.
	// EMAIL_PROVIDER=ses replaces the chain with SES (selectEmailSender).
	sender, err := selectEmailSender(cfg, log)
	if err != nil {
		return nil, nil, nil, err
	}
	sender = notification.WithAllowlist(sender, email.ParseAllowlist(os.Getenv("EMAIL_RECIPIENT_ALLOWLIST")), log)

	// ─── Notification template loader ───────────────────────────────────
	// DB-backed templates with embedded fallback. tesserix-home authors
	// templates over the cross-DB grant; the loader reads them with a
	// 5-minute TTL cache and falls back to the embedded version on miss
	// or DB error so emails keep flowing during outages. SeedFromEmbedded
	// is idempotent (ON CONFLICT DO NOTHING) so the first boot after
	// migration 0013 ships byte-identical output to the embedded path.
	templateLoader := notification.NewLoader(conn)
	{
		seedCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if seedErr := templateLoader.SeedFromEmbedded(seedCtx); seedErr != nil {
			log.Warn("notification: template seed failed (continuing with embedded fallback)", "err", seedErr)
		}
		cancel()
	}

	// ─── OpenFGA client ────────────────────────────────────────────────
	// FGA_STORE_ID can be set explicitly via env. If not, we discover the
	// store named "mark8ly-platform" automatically — that's the store
	// created by infra/dev/seed/fga-init.sh, so a fresh `make dev` self-
	// bootstraps without anyone hand-managing the store ID.
	//
	// Discovery failing is fatal. It used to log a Warn and continue with
	// a nil client, which meant a slow OpenFGA start did not stop the
	// server — it started it without authorisation, and GET /tenants/:id/me
	// answered "owner" to anyone. Serving no authz is worse than not
	// serving: marketplace-api exits here for the same reason.
	// AUTHZ_BACKEND=postgres answers the same model from public.tenant_members /
	// public.store_members, so there is no OpenFGA store to discover.
	var fga authz.Client
	if cfg.AuthzBackend == "postgres" {
		sqlDB, derr := conn.DB()
		if derr != nil {
			log.Error("authz: postgres roles", "err", derr)
			os.Exit(1)
		}
		fga = authzpg.New(sqlDB)
		log.Info("authz: postgres roles")
	} else {
		storeID := cfg.FGAStoreID
		if storeID == "" {
			discoverCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			discovered, derr := authz.DiscoverStoreID(discoverCtx, cfg.FGAAPIURL, authz.FGAStoreName)
			cancel()
			if derr != nil {
				log.Error("authz: discover store", "err", derr, "api_url", cfg.FGAAPIURL)
				os.Exit(1)
			}
			if discovered == "" {
				log.Error("authz: store not found — bring up openfga-seed first",
					"store_name", authz.FGAStoreName, "api_url", cfg.FGAAPIURL)
				os.Exit(1)
			}
			storeID = discovered
			log.Info("authz: discovered openfga store", "store_id", storeID)
		}

		fga, err = authz.New(authz.Config{
			APIURL:  cfg.FGAAPIURL,
			StoreID: storeID,
		})
		if err != nil {
			log.Error("authz: openfga client", "err", err)
			os.Exit(1)
		}
	}

	// ─── Domains ───────────────────────────────────────────────────────
	locationHandler := location.NewHandler(location.NewService(location.NewRepository(conn)))

	tenantRepo := tenant.NewRepository(conn)
	tenantSvc := tenant.NewService(tenantRepo, fga)
	tenantHandler := tenant.NewHandler(tenantSvc, fga)

	// Phase Q — store domain.
	storeRepo := store.NewRepository(conn)
	// The plan lives in the marketplace's public.store_subscriptions; this
	// connection's search_path is the platform schema, hence the qualified name.
	storeSvc := store.NewService(storeRepo, fga).WithStoreLimit(func(ctx context.Context, tenantID string) (int, error) {
		var plan string
		err := conn.WithContext(ctx).Raw(`SELECT plan FROM public.store_subscriptions WHERE tenant_id = ?
			ORDER BY CASE plan WHEN 'marketplace' THEN 4 WHEN 'pro' THEN 3 WHEN 'studio' THEN 2 WHEN 'starter' THEN 1 ELSE 0 END DESC
			LIMIT 1`, tenantID).Scan(&plan).Error
		if err != nil {
			return 0, err
		}
		if plan == "" {
			plan = string(subscription.PlanTrial)
		}
		return plangate.Limit(subscription.SubscriptionPlan(plan), plangate.FeatureStores), nil
	})
	storeHandler := store.NewHandler(storeSvc, fga)

	// In dev/test environments, capture plaintext magic-link tokens so the
	// e2e suite can bypass the inbox. nil in prod — verification.Service
	// no-ops the recorder call when nil.
	var tokenRecorder *testhelper.TokenRecorder
	var invitationRec *testhelper.InvitationTokenRecorder
	if cfg.Env != "prod" {
		tokenRecorder = testhelper.NewTokenRecorder()
		invitationRec = testhelper.NewInvitationTokenRecorder()
	}

	verifSvc := verification.NewService(
		verification.NewRepository(conn),
		verification.Config{
			Sender:        sender,
			Loader:        templateLoader,
			EmailFrom:     emailFrom,
			SupportEmail:  cfg.SupportEmail,
			VerifyURLBase: cfg.OnboardingBaseURL,
			Recorder:      tokenRecorder,
		},
	)
	verifHandler := verification.NewHandler(verifSvc)

	vendorClient := marketplaceapi.NewVendorClient(cfg.MarketplaceAPIURL, cfg.MarketplaceInternalAuthSecret)

	// ─── Identity provider ─────────────────────────────────────────────
	// Provisions the merchant at onboarding completion (#685) and invited
	// teammates at accept, and deletes accounts. Zitadel on GKE, Cognito
	// under IDENTITY_PROVIDER=cognito; a true nil (every downstream
	// behaviour byte-identical to before) when Zitadel is not enabled. A
	// misconfiguration panics rather than quietly onboarding merchants who
	// can never sign in — see selectIdentityProvider's doc.
	sqlConn, err := conn.DB()
	if err != nil {
		log.Error("identity provider: db handle", "err", err)
		panic(err)
	}
	identityProvider, idpErr := selectIdentityProvider(cfg, sqlConn)
	if idpErr != nil {
		log.Error("identity provider wiring", "err", idpErr)
		panic(idpErr)
	}

	chatHandler, err := onboardingChatHandler(cfg)
	if err != nil {
		log.Error("onboarding chat configuration invalid", "err", err)
		os.Exit(1)
	}
	onboardingRepo := onboarding.NewRepository(conn)
	onboardingSvc := onboarding.NewService(onboarding.Config{
		NoticesEnabled: cfg.SlackNoticesEnabled,
		DB:             conn,
		Repo:           onboardingRepo,
		Classifier: onboarding.NewClassifier(
			cfg.OnboardingInternalEmailDomains,
			cfg.OnboardingDemoEmails,
			cfg.OnboardingDemoSlugs,
		),
		TenantRepo:            tenantRepo,
		StoreRepo:             storeRepo,
		Sender:                sender,
		Loader:                templateLoader,
		EmailFrom:             emailFrom,
		AdminURLTemplate:      cfg.AdminBaseURLTemplate,
		StorefrontURLTemplate: cfg.StorefrontBaseURLTemplate,
		SupportEmail:          cfg.SupportEmail,
		VendorClient:          vendorClient,
		Provisioner:           identityProvider,
		Owners:                fga,
	})
	onboardingHandler := onboarding.NewHandler(onboardingSvc, verifSvc)
	// Maintenance (#1576): new sign-ups pause while onboarding is closed.
	onboardingHandler.SignupGate = maint.Guard(maintenance.Onboarding)

	// ─── Invitations (Phase P) ─────────────────────────────────────────
	// The accept URL is built from cfg.AdminBaseURLTemplate. In dev
	// the template is a flat host (http://localhost:4202); in prod it
	// becomes a per-slug template (https://{slug}-admin.mark8ly.com).
	// Supports both the {slug} placeholder (Helm chart convention) and
	// the %s printf verb (legacy), so ops can pick either without a
	// code change.
	adminBase := cfg.AdminBaseURLTemplate
	acceptURL := func(slug, token string) string {
		base := adminBase
		switch {
		case strings.Contains(adminBase, "{slug}"):
			base = strings.ReplaceAll(adminBase, "{slug}", slug)
		case strings.Contains(adminBase, "%s"):
			base = fmt.Sprintf(adminBase, slug)
		}
		return base + "/accept-invite?token=" + token
	}
	// Cross-service audit client — posts staff lifecycle events to
	// marketplace-api's /internal/audit-events ingest. Empty URL or
	// secret disables it (dev convenience).
	auditClient := audit.New(cfg.MarketplaceAPIURL, cfg.AuditIngestSecret, log)

	// ─── Password-reset provider (#524 phase 5) ─────────────────────────
	// Wires the /internal/auth/password-reset/* endpoints used by the
	// admin BFF: the reset-link flow on Zitadel, the email-code flow on
	// Cognito. See selectPasswordReset's doc (provider_wiring.go).
	//
	// A misconfigured-but-enabled provider must fail startup loudly rather
	// than degrade silently; panic here mirrors every other startup
	// failure in this file.
	resetProvider, resetCodes, providerErr := selectPasswordReset(cfg, identityProvider)
	if providerErr != nil {
		log.Error("password reset provider selection", "err", providerErr)
		panic(providerErr)
	}

	var authHandler *auth.Handler
	if resetProvider != nil || resetCodes != nil {
		var passkeys auth.PasskeyRemover
		if cfg.IdentityProvider == "cognito" {
			passkeys = &passkey.ResetRemover{
				Store:    passkey.NewStore(sqlConn, cfg.CognitoSellerPoolID),
				Sessions: usersessions.NewRepository(sqlConn),
				Pool:     cfg.CognitoSellerPoolID,
				Tenants:  fga,
				Emit:     func(ev signinaudit.Event) { auditClient.EmitAsync(audit.Event(ev)) },
				Logger:   log,
			}
		}
		authSvc := auth.NewService(auth.Config{
			Admin:             resetProvider,
			Codes:             resetCodes,
			Passkeys:          passkeys,
			Sender:            sender,
			Loader:            templateLoader,
			EmailFrom:         emailFrom,
			SupportEmail:      cfg.SupportEmail,
			AdminResetBaseURL: cfg.AdminResetBaseURL,
			Logger:            log,
		})
		authHandler = auth.NewHandler(authSvc, log)
		log.Info("auth: password reset enabled",
			"identity_provider", cfg.IdentityProvider, "reset_url", cfg.AdminResetBaseURL)
	} else {
		log.Warn("auth: password reset disabled — ZITADEL_ENABLED is not set")
	}

	// The Zitadel provisioner, kept at its CONCRETE type for the SSO identity
	// routes (mark8ly#820), which only Zitadel serves: nil under Cognito, so
	// the routes stay unmounted. Built through buildZitadelProvisioner so a
	// "not configured" value is a nil pointer ssoUsersRegistrar can see,
	// never a typed nil inside an interface.
	ssoUsersProvisioner, ssoProvErr := buildZitadelProvisioner(cfg)
	if ssoProvErr != nil {
		log.Error("sso users provisioner wiring", "err", ssoProvErr)
		panic(ssoProvErr)
	}

	invitationSvc := invitation.NewService(invitation.Config{
		Repo:         invitation.NewRepository(conn),
		TenantRepo:   tenantRepo,
		StoreRepo:    storeRepo,
		FGA:          fga,
		Sender:       sender,
		Loader:       templateLoader,
		EmailFrom:    emailFrom,
		SupportEmail: cfg.SupportEmail,
		AcceptURL:    acceptURL,
		Recorder:     invitationRec,
		Audit:        auditClient,
		Provisioner:  identityProvider,
		// Ownership transfer (#1699).
		TransferRepo:    invitation.NewTransferRepository(conn),
		OwnerChangeRepo: invitation.NewOwnerChangeRepository(conn),
		TransferAcceptURL: func(slug, token string) string {
			return strings.TrimSuffix(acceptURL(slug, token), "/accept-invite?token="+token) + "/accept-transfer?token=" + token
		},
		DB:      conn,
		Outbox:  outbox.EnqueueAfter,
		Billing: vendorClient,
	})
	invitationHandler := invitation.NewHandler(invitationSvc)

	// ─── Account teardown (Task 5) / operator tenant purge (#288) ───────
	// The operator teardown path (#288) needs neither FGA nor an
	// account-deletion provider to function — its cleanup of both is
	// best-effort post-commit — so the service is constructed
	// unconditionally and its route is mounted unconditionally below.
	// Only the MERCHANT DeleteAccount route stays gated: it calls
	// fga.GetRole and gip.DeleteAccount with no internal nil-check and
	// would panic on first call.
	//
	// identityProvider already comes from selectIdentityProvider as a
	// genuinely nil-or-real interface value (never a typed nil) — see
	// that function's doc and newAccountService's doc for the trap this
	// avoids.
	accountSvc := newAccountService(conn, tenantRepo, fga, identityProvider, outbox.EnqueueAfter, log)
	accountSvc.SetPrimaryOwner(invitation.OwnerOf(tenantRepo)) // co-owners can't tear the store down (#1565)
	if cfg.SlackNoticesEnabled {
		accountSvc.EnableDeletedNotice(vendorClient)
	}
	deletedNotice, err := deletedNoticeHandler(cfg)
	if err != nil {
		log.Error("account deleted notice configuration invalid", "err", err)
		os.Exit(1)
	}
	accountHandler := account.NewHandler(accountSvc)
	merchantAccountRoutes := fga != nil && identityProvider != nil
	if !merchantAccountRoutes {
		log.Warn("account: merchant teardown endpoint disabled — missing OpenFGA store or ZITADEL_ENABLED; operator teardown (#288) stays mounted")
	}

	// ─── Outbox drainer ────────────────────────────────────────────────
	drainer := outbox.NewDrainer(conn, log, outbox.Config{})
	drainer.Register(onboarding.SignupNoticeOutboxKind, chatHandler)
	if fga != nil {
		drainer.Register(onboarding.FGAOutboxKind, onboarding.NewFGAOutboxHandler(fga))
	}
	// vendorClient is unconditionally constructed above (Line ~189) — its
	// HTTP calls degrade gracefully (returned as errors, retried by the
	// drainer) rather than panicking, so no nil guard is needed here.
	// Registered even when accountHandler is disabled: the teardown
	// endpoint being off (missing FGA/GIP) doesn't mean no rows will ever
	// need draining — e.g. rows enqueued before a config change rolls out.
	drainer.Register(account.TenantDeletedOutboxKind, account.NewTenantDeletedHandler(vendorClient))
	drainer.Register(account.TenantDeletedNoticeOutboxKind, deletedNotice)
	drainer.Register(invitation.OwnerTransferredOutboxKind, invitation.NewOwnerTransferredHandler(fga, vendorClient, identityProvider != nil, invitation.OwnerOf(tenantRepo)))

	// ─── HTTP routes ───────────────────────────────────────────────────
	r := httpserver.New(cfg.Env, log)
	// Trace every request. No-op spans when telemetry is disabled, so this
	// is safe to install unconditionally.
	r.Use(otelgin.Middleware(serviceName))

	// The Tesserix console's contract surface (#720 Task 3), authenticated
	// by IAM (platformauth). Mounted under platformadmin.MountPrefix
	// (/api/v1/platform), never /api/v1/admin — see the Register doc
	// comment in internal/platformadmin/routes.go for why. A nil
	// platformIAM leaves this mounted but inert (503 not_configured on
	// every request), matching marketplace-api's platformadmin surface.
	platformadmin.Register(r.Group(platformadmin.MountPrefix), platformadmin.Deps{
		DB:      conn,
		Logger:  log,
		IAM:     platformIAM,
		Emitter: auditClient,
		// mark8ly#720 Task 5: the auth/onboarding half of the email
		// template registry. EmailTemplateRegistry wraps the SAME
		// templateLoader the real send path (notification.NewHandler,
		// below) reads, so an operator's edit is visible to actual sends
		// immediately, not just to this surface's own preview — see
		// emailtemplates.Registry's doc comment.
		EmailTemplates:          emailtemplates.NewStore(conn),
		EmailTemplateRegistry:   emailtemplates.NewRegistry(templateLoader),
		EmailTemplateTestSender: emailtemplates.NewNotificationTestSender(sender, emailFrom),
	})

	v1 := r.Group("/api/v1")
	// The onboarding app's maintenance read (it calls this service, under /platform).
	v1.GET("/maintenance", maint.Handler())
	testimonialHandler := testimonial.NewHandler(conn, fga)
	testimonialHandler.RegisterPublic(v1)
	// /internal/* is the in-cluster trust surface — admin BFF, auth-bff,
	// marketplace-api call into here. The route-to-guard mapping lives in
	// internal/routes so it can be TESTED (#323): while it was inline
	// here, moving an estate-wide handler onto the permissive guard left
	// the build and the whole test suite green, and the downgrade would
	// have shipped undetected.
	//
	// Handlers that also mount on /api/v1 are wrapped so that both halves
	// stay at their original call sites; MountInternal only decides which
	// /internal guard each one sits behind.
	notificationHandler := notification.NewHandler(templateLoader, sender, emailFrom)
	routes.MountInternal(r, cfg.InternalAuthSecret, routes.InternalHandlers{
		TenantDirectory:     tenantHandler.RegisterDirectory,
		TenantLifecycle:     tenantHandler.RegisterLifecycle,
		OnboardingAnalytics: onboardingHandler.RegisterAnalytics,
		EstateCounts:        estate.NewHandler(estate.NewRepository(conn)).Register,
		EstateUsers:         estateuser.NewHandler(estateuser.NewRepository(conn)).Register,
		AccountOperator:     accountHandler.RegisterOperator,
		SSOUsers:            ssoUsersRegistrar(ssoUsersProvisioner, fga),
		Testimonials:        testimonialHandler.RegisterInternal,

		Tenant:          func(g *gin.RouterGroup) { tenantHandler.Register(v1, g) },
		Store:           func(g *gin.RouterGroup) { storeHandler.Register(v1, g) },
		Invitation:      func(g *gin.RouterGroup) { invitationHandler.Register(v1, g) },
		Auth:            authInternalRegistrar(authHandler),
		MerchantAccount: merchantAccountRegistrar(merchantAccountRoutes, accountHandler),
		Notification:    notificationHandler.Register,
	})

	locationHandler.Register(v1)
	verifHandler.Register(v1)
	onboardingHandler.Register(v1)

	// e2e helper routes — only mounted outside production. Gives Playwright
	// a way to grab the latest magic-link token for an email without
	// reading the inbox.
	if tokenRecorder != nil {
		testhelper.NewHandler(tokenRecorder, invitationRec).
			WithOnboardingSessionLookup(func(ctx context.Context, email string) (any, error) {
				return onboardingRepo.LatestByEmail(ctx, email)
			}).
			Register(v1)
	}

	startWorkers := func(ctx context.Context) {
		drainer.Start(ctx)
		go func() { <-ctx.Done(); drainer.Stop() }()
	}
	return r, startWorkers, notificationHandler.Send, nil
}

// authInternalRegistrar returns nil when the auth handler is not
// configured, preserving main.go's original `if authHandler != nil`
// guard. A nil Registrar is skipped by routes.MountInternal — the typed
// nil is deliberate here: returning a non-nil closure that wraps a nil
// handler would make the skip unreachable and dispatch on a nil receiver
// (the shape #341 was filed for).
func authInternalRegistrar(h *auth.Handler) routes.Registrar {
	if h == nil {
		return nil
	}
	return h.Register
}

// merchantAccountRegistrar mirrors main.go's `if merchantAccountRoutes`
// guard: the merchant-facing account routes are mounted only when both
// FGA and the GIP admin client are available.
func merchantAccountRegistrar(enabled bool, h *account.Handler) routes.Registrar {
	if !enabled || h == nil {
		return nil
	}
	return h.Register
}
