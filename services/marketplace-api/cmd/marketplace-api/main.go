// Command marketplace-api is the marketplace-api HTTP entrypoint.
//
// It does NOT run migrations. On startup it asserts the DB is at the
// expected schema version and refuses to start otherwise — the safety
// net that guarantees the API never runs against a wrong schema.
//
// MODE selects which Gin engine(s) to construct. In production, two
// Knative Services run the same image with MODE=admin and MODE=storefront
// respectively. In local dev, MODE=both (the default) runs a single
// process with both engines mounted on one port.
package main

import (
	"cmp"
	"context"
	"errors"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/notify"
	platformserver "github.com/mark8ly/marketplace-api/internal/platform/server"
	"github.com/mark8ly/marketplace-api/internal/platform/slack"
	"github.com/mark8ly/marketplace-api/internal/ratelimit"
	"github.com/mark8ly/platformauth"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"cloud.google.com/go/storage"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	"github.com/robfig/cron/v3"

	"github.com/aws/aws-sdk-go-v2/service/sts"
	marketplaceapi "github.com/mark8ly/marketplace-api"
	"github.com/mark8ly/marketplace-api/internal/aigateway"
	"github.com/mark8ly/marketplace-api/internal/aisetup"
	"github.com/mark8ly/marketplace-api/internal/analytics"
	"github.com/mark8ly/marketplace-api/internal/apikeys"
	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/authbffclient"
	"github.com/mark8ly/marketplace-api/internal/authz"
	authzpg "github.com/mark8ly/marketplace-api/internal/authz/pg"
	"github.com/mark8ly/marketplace-api/internal/awssign"
	"github.com/mark8ly/marketplace-api/internal/bao"
	"github.com/mark8ly/marketplace-api/internal/billing/appaddon"
	appcredspkg "github.com/mark8ly/marketplace-api/internal/billing/appcreds"
	"github.com/mark8ly/marketplace-api/internal/billing/dispatch"
	"github.com/mark8ly/marketplace-api/internal/billing/gate"
	"github.com/mark8ly/marketplace-api/internal/billing/migration"
	"github.com/mark8ly/marketplace-api/internal/billing/pricing"
	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/billing/tax"
	"github.com/mark8ly/marketplace-api/internal/billing/tax/revalidation"
	"github.com/mark8ly/marketplace-api/internal/billing/tax/seaqueue"
	"github.com/mark8ly/marketplace-api/internal/billing/tax/taxreg"
	"github.com/mark8ly/marketplace-api/internal/billing/tenantdiscount"
	"github.com/mark8ly/marketplace-api/internal/billing/trial"
	"github.com/mark8ly/marketplace-api/internal/billingarchive"
	"github.com/mark8ly/marketplace-api/internal/blobreap"
	"github.com/mark8ly/marketplace-api/internal/branding"
	"github.com/mark8ly/marketplace-api/internal/breakglass"
	"github.com/mark8ly/marketplace-api/internal/campaign"
	"github.com/mark8ly/marketplace-api/internal/campaignbudget"
	"github.com/mark8ly/marketplace-api/internal/campaignbudget/concurrency"
	campaignbudgetcron "github.com/mark8ly/marketplace-api/internal/campaignbudget/cron"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/category"
	"github.com/mark8ly/marketplace-api/internal/cfclient"
	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/internal/coupon"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/csvjob"
	"github.com/mark8ly/marketplace-api/internal/customer"
	"github.com/mark8ly/marketplace-api/internal/customerportal"
	"github.com/mark8ly/marketplace-api/internal/delivery"
	"github.com/mark8ly/marketplace-api/internal/displayname"
	"github.com/mark8ly/marketplace-api/internal/domain"
	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/emailevents"
	"github.com/mark8ly/marketplace-api/internal/emaillog"
	"github.com/mark8ly/marketplace-api/internal/emailtemplates"
	"github.com/mark8ly/marketplace-api/internal/estatecounts"
	"github.com/mark8ly/marketplace-api/internal/estateuserdir"
	"github.com/mark8ly/marketplace-api/internal/giftcard"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
	"github.com/mark8ly/marketplace-api/internal/handlers/internalsvc"
	"github.com/mark8ly/marketplace-api/internal/handlers/platformadmin"
	"github.com/mark8ly/marketplace-api/internal/handlers/public"
	"github.com/mark8ly/marketplace-api/internal/handlers/storefront"
	"github.com/mark8ly/marketplace-api/internal/handlers/testroutes"
	"github.com/mark8ly/marketplace-api/internal/handlers/webhooks"
	"github.com/mark8ly/marketplace-api/internal/health"
	"github.com/mark8ly/marketplace-api/internal/instore"
	"github.com/mark8ly/marketplace-api/internal/ipprivacy"
	"github.com/mark8ly/marketplace-api/internal/journal"
	"github.com/mark8ly/marketplace-api/internal/k8sprov"
	"github.com/mark8ly/marketplace-api/internal/loyalty"
	"github.com/mark8ly/marketplace-api/internal/maintenance"
	"github.com/mark8ly/marketplace-api/internal/media"
	"github.com/mark8ly/marketplace-api/internal/merchantmail"
	"github.com/mark8ly/marketplace-api/internal/metrics"
	"github.com/mark8ly/marketplace-api/internal/mode"
	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/internal/notifyme"
	"github.com/mark8ly/marketplace-api/internal/observability"
	"github.com/mark8ly/marketplace-api/internal/onboardingfunnel"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/orderdoc"
	"github.com/mark8ly/marketplace-api/internal/orderrefund"
	"github.com/mark8ly/marketplace-api/internal/outbox"
	"github.com/mark8ly/marketplace-api/internal/page"
	"github.com/mark8ly/marketplace-api/internal/payment"
	"github.com/mark8ly/marketplace-api/internal/payment/stripewebhook"
	"github.com/mark8ly/marketplace-api/internal/personalisationupload"
	"github.com/mark8ly/marketplace-api/internal/plangate"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/internal/promo"
	"github.com/mark8ly/marketplace-api/internal/push"
	"github.com/mark8ly/marketplace-api/internal/pushevents"
	"github.com/mark8ly/marketplace-api/internal/reconciliation"
	"github.com/mark8ly/marketplace-api/internal/refund"
	"github.com/mark8ly/marketplace-api/internal/review"
	"github.com/mark8ly/marketplace-api/internal/shipmentcancel"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/shippingconnect"
	"github.com/mark8ly/marketplace-api/internal/signup"
	"github.com/mark8ly/marketplace-api/internal/sso"
	"github.com/mark8ly/marketplace-api/internal/stockhold"
	"github.com/mark8ly/marketplace-api/internal/storeidentity"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/cancel"
	"github.com/mark8ly/marketplace-api/internal/subscription/dunning"
	"github.com/mark8ly/marketplace-api/internal/subscription/harddelete"
	"github.com/mark8ly/marketplace-api/internal/subscription/keepstore"
	"github.com/mark8ly/marketplace-api/internal/subscription/lifecycle"
	"github.com/mark8ly/marketplace-api/internal/subscription/planchange"
	"github.com/mark8ly/marketplace-api/internal/subscription/readonly"
	"github.com/mark8ly/marketplace-api/internal/teamproxy"
	"github.com/mark8ly/marketplace-api/internal/tenantdirectory"
	"github.com/mark8ly/marketplace-api/internal/tenantgate"
	"github.com/mark8ly/marketplace-api/internal/tenantlifecycle"
	"github.com/mark8ly/marketplace-api/internal/tenantpurge"
	"github.com/mark8ly/marketplace-api/internal/ticket"
	"github.com/mark8ly/marketplace-api/internal/userprofile"
	"github.com/mark8ly/marketplace-api/internal/vendor"
	"github.com/mark8ly/marketplace-api/internal/webhook"
	"github.com/mark8ly/marketplace-api/internal/webhook/ssrfguard"
	"github.com/mark8ly/marketplace-api/internal/webhookevents"
	"github.com/mark8ly/marketplace-api/internal/webhookprune"
	wlfirebase "github.com/mark8ly/marketplace-api/internal/whitelabel/firebase"
	wllifecycle "github.com/mark8ly/marketplace-api/internal/whitelabel/lifecycle"
	"github.com/mark8ly/marketplace-api/internal/wishlist"
	"github.com/mark8ly/marketplace-api/pkg/config"
	"github.com/mark8ly/marketplace-api/pkg/db"
	"github.com/mark8ly/marketplace-api/pkg/httpserver"
	"github.com/mark8ly/marketplace-api/pkg/logger"
	"github.com/mark8ly/marketplace-api/pkg/migrate"
	"github.com/mark8ly/onboard"
)

// stripeClientAdapter wraps the package-level billingstripe helpers into the
// subscription.StripeClient interface. It exists only to avoid refactoring
// the subscription.Service signature as part of P2 wiring.
type stripeClientAdapter struct {
	c *billingstripe.Client
}

func (a *stripeClientAdapter) CreateCustomer(ctx context.Context, email, name string) (string, error) {
	cu, err := billingstripe.CreateCustomer(ctx, a.c, billingstripe.CreateCustomerInput{
		// StoreID/TenantID are not in the legacy StripeClient interface; passed
		// as empty strings here. TODO(P3): rewire to pass them from CheckoutInput.
		Email: email,
		Name:  name,
	})
	if err != nil {
		return "", err
	}
	return cu.ID, nil
}

func (a *stripeClientAdapter) CreateCheckoutSession(ctx context.Context, customerID string, plan subscription.SubscriptionPlan, successURL, cancelURL string) (string, error) {
	// The legacy interface carries no PriceID or Currency. Use the Developed
	// monthly descriptor to supply a sensible currency default.
	// TODO(P3): pass PriceID + Currency from a richer CheckoutInput so the
	// correct price object is selected per store locale.
	desc := pricing.MustGetDescriptor(pricing.Plan(plan), pricing.PeriodMonthly, pricing.TierDeveloped)
	sess, err := billingstripe.CreateCheckoutSession(ctx, a.c, billingstripe.CheckoutInput{
		CustomerID: customerID,
		PriceID:    "", // placeholder — real price ID populated once the catalog's Prices exist in Stripe (published by the console, #303); 400s here are pre-existing (nil client = always broken)
		Currency:   desc.Baseline.Currency,
		Plan:       string(plan),
		Period:     string(pricing.PeriodMonthly),
		SuccessURL: successURL,
		CancelURL:  cancelURL,
	})
	if err != nil {
		return "", err
	}
	return sess.URL, nil
}

func (a *stripeClientAdapter) CreatePortalSession(ctx context.Context, customerID, returnURL string) (string, error) {
	// The legacy interface has no StoreID; use customerID as the idempotency
	// bucket key — safe because Stripe portal sessions are customer-scoped.
	ps, err := billingstripe.CreatePortalSession(ctx, a.c, billingstripe.PortalInput{
		StoreID:    customerID,
		CustomerID: customerID,
		ReturnURL:  returnURL,
	})
	if err != nil {
		return "", err
	}
	return ps.URL, nil
}

// trialStripeAdapter adapts the billing Stripe client to
// trial.StripeTrialUpdater. It exists so the trial package depends on a
// two-method interface it declares itself rather than on the whole client.
type trialStripeAdapter struct{ c *billingstripe.Client }

func (a *trialStripeAdapter) GetSubscription(ctx context.Context, id string) (*billingstripe.Subscription, error) {
	return billingstripe.GetSubscription(ctx, a.c, id)
}

// promoTrialStripe returns the trial updater for a billing client, keeping the
// interface a TRUE nil when there is no client. Written once because both
// promo.Service constructions need it and a copy that forgot the nil check
// would panic inside an open transaction — see trial.NewExtender.
func promoTrialStripe(c *billingstripe.Client) trial.StripeTrialUpdater {
	if c == nil {
		return nil
	}
	return &trialStripeAdapter{c: c}
}

func (a *trialStripeAdapter) UpdateTrialEnd(ctx context.Context, in billingstripe.UpdateTrialEndParams) (*billingstripe.Subscription, error) {
	return billingstripe.UpdateTrialEnd(ctx, a.c, in)
}

// stubPlatformClient is a placeholder stores.Client that always returns
// ErrPlatformUnavailable. M5a tests pre-seed the stores projection via
// raw SQL so the middleware never invokes the client. M5b replaces this
// with a real HTTP client to platform-api.
type stubPlatformClient struct{}

func (stubPlatformClient) GetStore(ctx context.Context, tenantID, storeID string) (*stores.Store, error) {
	return nil, stores.ErrPlatformUnavailable
}

func (stubPlatformClient) GetStoreBySlug(ctx context.Context, slug string) (*stores.Store, error) {
	return nil, stores.ErrPlatformUnavailable
}

// lifecycleSkipCounter adapts the shared skipped-emails CounterVec to
// lifecycle.SkipCounter. Separate from dunning's adapter because the two
// packages declare their own consumer-side interfaces.
type lifecycleSkipCounter struct{ cv *prometheus.CounterVec }

func (l lifecycleSkipCounter) WithTemplateReason(template, reason string) lifecycle.CounterIncrementer {
	return l.cv.WithLabelValues(template, reason)
}

// lifecycleSentCounter adapts the shared delivered-emails CounterVec to
// lifecycle.SentCounter — win_back_day30 has no per-feature sent counter of
// its own, so without this the sent+skipped identity would be false for it.
type lifecycleSentCounter struct{ cv *prometheus.CounterVec }

func (l lifecycleSentCounter) WithTemplate(template string) lifecycle.CounterIncrementer {
	return l.cv.WithLabelValues(template)
}

// dispatchSkipCounter / dispatchSentCounter do the same for the
// trial_started_billed confirmation emitted from the invoice.paid webhook.
type dispatchSkipCounter struct{ cv *prometheus.CounterVec }

func (d dispatchSkipCounter) WithTemplateReason(template, reason string) dispatch.CounterIncrementer {
	return d.cv.WithLabelValues(template, reason)
}

type dispatchSentCounter struct{ cv *prometheus.CounterVec }

func (d dispatchSentCounter) WithTemplate(template string) dispatch.CounterIncrementer {
	return d.cv.WithLabelValues(template)
}

// trialSkipCounter / trialSentCounter do the same for the trial_expired
// notice emitted by the trial expiry cron.
type trialSkipCounter struct{ cv *prometheus.CounterVec }

func (t trialSkipCounter) WithTemplateReason(template, reason string) trial.CounterIncrementer {
	return t.cv.WithLabelValues(template, reason)
}

type trialSentCounter struct{ cv *prometheus.CounterVec }

func (t trialSentCounter) WithTemplate(template string) trial.CounterIncrementer {
	return t.cv.WithLabelValues(template)
}

// migrationSkipCounter / migrationSentCounter do the same again for the
// migration fast-path decision notices (#703).
//
// A third near-identical pair rather than reusing the trial ones: each
// package declares its own CounterIncrementer, and Go requires the return
// type to match exactly, so trialSentCounter cannot satisfy
// migration.SentCounter however alike they look.
type migrationSkipCounter struct{ cv *prometheus.CounterVec }

func (m migrationSkipCounter) WithTemplateReason(template, reason string) migration.CounterIncrementer {
	return m.cv.WithLabelValues(template, reason)
}

type migrationSentCounter struct{ cv *prometheus.CounterVec }

func (m migrationSentCounter) WithTemplate(template string) migration.CounterIncrementer {
	return m.cv.WithLabelValues(template)
}

// otelServiceName is the OpenTelemetry service.name reported for traces and
// metrics. Both MODE variants (admin/storefront) run the same binary/image,
// so they share one logical service name; the MODE is distinguished via
// resource/span attributes downstream.
const otelServiceName = "mark8ly-marketplace-api"

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}
	log := logger.New(cfg.Env)
	slog.SetDefault(log)
	if table := os.Getenv("RATE_LIMIT_TABLE"); table != "" {
		awsCfg, quotaErr := awsconfig.LoadDefaultConfig(context.Background())
		if quotaErr != nil {
			log.Error("quota configuration unavailable")
			os.Exit(1)
		}
		ratelimit.InstallShared(ratelimit.NewShared(ratelimit.NewDynamoStore(dynamodb.NewFromConfig(awsCfg, func(o *dynamodb.Options) { o.RetryMaxAttempts = 1 }), table)))
	} else if os.Getenv("RATE_LIMIT_REQUIRE_SHARED") == "true" || os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		log.Error("shared quota store is required")
		os.Exit(1)
	}

	// OpenTelemetry — traces + metrics over OTLP gRPC to the in-cluster
	// collector. No-op when OTEL_EXPORTER_OTLP_ENDPOINT is unset (local dev).
	otelShutdown, err := observability.Init(context.Background(), otelServiceName)
	if err != nil {
		log.Error("otel init", "err", err)
		os.Exit(1)
	}
	defer func() {
		if err := otelShutdown(context.Background()); err != nil {
			log.Error("otel shutdown", "err", err)
		}
	}()
	// Error reporting: panics and 5xx answers go to Sentry when SENTRY_DSN is set.
	// A bad DSN must not stop the API: it serves without error reporting and says so.
	if on, err := observability.InitSentry(cfg.SentryDSN); err != nil {
		log.Error("sentry init failed; errors are not reported", "err", err)
	} else if on {
		log.Info("sentry: reporting errors")
	}

	// The platform console's IAM caller identity on AWS; nil (platform admin
	// surface inert, 503) when PLATFORM_FEDERATION_ROLE_ARN is unset.
	// Half-configured refuses to start.
	platformIAM, err := platformauth.IAMAuthFromEnv(context.Background())
	if err != nil {
		log.Error("platform admin: IAM caller identity", "err", err)
		os.Exit(1)
	}

	m, err := mode.Parse(cfg.Mode)
	if err != nil {
		log.Error("invalid MODE", "err", err)
		os.Exit(2)
	}
	log.Info("boot", slog.String("mode", string(m)), slog.Int("port", cfg.HTTPPort), slog.Bool("run_workers", cfg.RunWorkers))
	if !cfg.RunWorkers {
		// Loud on purpose: a deployment where nothing runs the workers looks healthy
		// while outbox, webhooks, CSV imports and every cron silently stop.
		log.Warn("RUN_WORKERS=false: background loops and crons are NOT running in this process; a separate workers deployment must")
	}

	// Verify schema version. Refuse to start on mismatch.
	mig, err := migrate.New(marketplaceapi.MigrationsFS, "migrations", cfg.DatabaseURL)
	if err != nil {
		log.Error("migrate init", "err", err)
		os.Exit(1)
	}
	if err := mig.AssertVersion(marketplaceapi.ExpectedSchemaVersion); err != nil {
		log.Error("schema version mismatch — run `make mp-migrate-up` first", "err", err)
		os.Exit(1)
	}

	// Open DB.
	conn, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		log.Error("db open", "err", err)
		os.Exit(1)
	}
	// Maintenance mode (#1576): every engine reads the state the backend
	// task's poller stores; see startMaintenancePoller.
	maint := maintenance.NewReader(conn, log)

	// Declared here rather than beside the uploader because the block
	// that builds the uploader and the blocks that wire tenant purge are
	// siblings inside main (#961).
	var purgeReaper *blobreap.Reaper

	// Same reason as purgeReaper: the buyer WRITE side (storefront) and
	// the merchant READ side (admin) are sibling blocks inside main, and
	// both must sign against the same private bucket with the same signer
	// (#968). Nil when MARKETPLACE_PRIVATE_GCS_BUCKET is unset.
	var privateArtworkUploader media.Uploader

	// Bucket names for the configured media store. GKE uses GCS; AWS sets
	// MARKETPLACE_MEDIA_STORE=s3. Everything below reads these two names.
	mediaBucket, privateMediaBucket := cfg.GCSBucket, cfg.PrivateGCSBucket
	var s3Client *s3.Client
	var s3Presign *s3.PresignClient
	switch cfg.MediaStore {
	case "", "gcs":
	case "s3":
		mediaBucket, privateMediaBucket = cfg.S3Bucket, cfg.PrivateS3Bucket
		awsCfg, aErr := awsconfig.LoadDefaultConfig(context.Background())
		if aErr != nil {
			log.Error("media: aws config", "err", aErr)
			os.Exit(1)
		}
		s3Client = s3.NewFromConfig(awsCfg, func(o *s3.Options) { o.UsePathStyle = cfg.S3PathStyle })
		s3Presign = s3.NewPresignClient(s3Client)
	default:
		log.Error("media: MARKETPLACE_MEDIA_STORE must be gcs or s3", "value", cfg.MediaStore)
		os.Exit(1)
	}
	// Public media is served (and stored) as <MediaPublicBaseURL>/<key>; upload URL
	// builders and the purge/erasure ownership check must agree on that form.
	if mediaBucket != "" && cfg.MediaPublicBaseURL != "" {
		media.SetPublicBase(mediaBucket, cfg.MediaPublicBaseURL)
	}

	// Buyer artwork lives in a SEPARATE, PRIVATE bucket (#960/#963).
	//
	// This deliberately does NOT reuse `uploader`. That one writes to
	// MARKETPLACE_GCS_BUCKET, whose objects are served from
	// storage.googleapis.com and are public-read — correct for product
	// photos, catastrophic for a photograph a buyer uploaded. Falling
	// back to it would publish exactly the thing the separate bucket
	// exists to protect, so there is no fallback: no private bucket,
	// no uploads and no downloads.
	//
	// Constructed here, well above both consumers, because the buyer
	// WRITE side (storefront, #963) and the merchant READ side (admin,
	// #968) must sign against the same bucket with the same signer. Two
	// constructions would be two chances to diverge.
	if privateMediaBucket != "" {
		if privateMediaBucket == mediaBucket {
			log.Error("personalisation uploads: MARKETPLACE_PRIVATE_GCS_BUCKET must not be the public media bucket",
				"bucket", privateMediaBucket)
			os.Exit(1)
		}
		if s3Client != nil {
			privateArtworkUploader = media.NewS3Uploader(s3Client, s3Presign, privateMediaBucket)
		} else {
			privCtx, privCancel := context.WithTimeout(context.Background(), 5*time.Second)
			privClient, pErr := storage.NewClient(privCtx)
			privCancel()
			if pErr != nil {
				log.Error("personalisation uploads: private gcs client", "err", pErr)
				os.Exit(1)
			}
			privateArtworkUploader = media.NewGCSUploader(privClient, privateMediaBucket)
			if cfg.GCSSignerSAEmail != "" {
				signCtx, signCancel := context.WithTimeout(context.Background(), 5*time.Second)
				signed, sErr := media.NewGCSUploaderWithIAMSigner(
					signCtx, privClient, privateMediaBucket, cfg.GCSSignerSAEmail)
				signCancel()
				if sErr != nil {
					log.Error("personalisation uploads: private gcs iam signer", "err", sErr)
					os.Exit(1)
				}
				privateArtworkUploader = signed
			}
		}
	}

	// Journal "coming soon" page email capture (#153). Built here,
	// unconditionally, rather than inside the admin-only wiring block
	// below: unlike delhiveryWebhookHandler it has no admin-specific
	// dependency (shipments, carrier secrets) — it only needs the DB
	// connection every mode already has. Mounted via RegisterPublic on
	// the same two engines (mode.Both, mode.Admin) as the rest of the
	// public group; see internal/handlers/public/routes.go for why a
	// tenant-free record is not on mode.Storefront.
	journalSubscribeHandler := public.NewJournalSubscribeHandler(
		journal.NewRepository(conn), journal.NewRateLimiter(), log)
	// Erasure counterpart to journalSubscribeHandler (migration 000125)
	// — a separate journal.RateLimiter instance rather than sharing
	// journalSubscribeHandler's, so a burst against one endpoint can't
	// lock a subscriber out of the other.
	journalUnsubscribeHandler := public.NewJournalUnsubscribeHandler(
		journal.NewRepository(conn), journal.NewRateLimiter(), log)

	// ─── Email templates loader (B1f) ───────────────────────────────────
	// DB-backed templates with embedded fallback. tesserix-home authors
	// templates over the cross-DB grant; loader reads with a 5-minute
	// TTL cache and falls back to embedded on miss / DB error so emails
	// keep flowing during outages. SeedFromEmbedded is idempotent so
	// the first boot after migration 000085 ships byte-identical output
	// to embedded.
	templateLoader := emailtemplates.NewLoader(conn)
	orderdoc.RegisterFallbacks(templateLoader)
	giftcard.RegisterFallbacks(templateLoader)
	{
		seedCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if seedErr := templateLoader.SeedFromEmbedded(seedCtx); seedErr != nil {
			log.Warn("emailtemplates: seed failed (continuing with embedded fallback)", "err", seedErr)
		}
		cancel()
	}
	// #381 — billing mail (dunning, trial cadence, payment-action, win-back,
	// trial-billed). Registered AFTER SeedFromEmbedded, deliberately: spec §4
	// says "no seed migration ... a key with no row simply renders from its
	// embedded default". Registration makes a key overridable from the
	// operator console; seeding it as a published row would mean the first
	// boot wins forever, because SeedFromEmbedded is ON CONFLICT DO NOTHING
	// and Loader.Render prefers a published row — so a later edit to
	// templates_content.go would deploy and silently never reach a merchant.
	// orderdoc/giftcard keep their existing seed-then-render behaviour: they
	// are registered above and so still seed, unchanged.
	email.RegisterFallbacks(templateLoader)
	// Test-send dispatcher used by /internal/templates/:key/test. nil
	// SendGrid key is acceptable — handler returns 503 with a clear
	// message so dev users don't get silent fail.
	templateTestSender := emailtemplates.NewSendGridTestSender(cfg.SendGridAPIKey, cfg.EmailFrom)
	templateHandler := emailtemplates.NewHandler(templateLoader, templateTestSender)
	// The same loader instance backs the platform admin authoring surface
	// (tesserix-home#588), which is why a save there can evict the send
	// path's cache in-process instead of pinging /internal/templates/refresh
	// over HTTP the way tesserix-home had to after its cross-DB write.
	templateStore := emailtemplates.NewStore(conn)

	// API key encryptor — AES-256-GCM in production, noop in dev.
	var apiKeyEncryptor crypto.Encryptor
	switch cfg.EncryptionMode {
	case "aes":
		if cfg.EncryptionKey == "" {
			log.Error("ENCRYPTION_KEY required when ENCRYPTION_MODE=aes")
			os.Exit(1)
		}
		key, decodeErr := crypto.DecodeKey(cfg.EncryptionKey)
		if decodeErr != nil {
			log.Error("invalid ENCRYPTION_KEY", "err", decodeErr)
			os.Exit(1)
		}
		enc, aesErr := crypto.NewAESEncryptor(key)
		if aesErr != nil {
			log.Error("create AES encryptor", "err", aesErr)
			os.Exit(1)
		}
		apiKeyEncryptor = enc
		log.Info("crypto: AES-256-GCM encryptor initialized")
	default:
		apiKeyEncryptor = crypto.NewNoopEncryptor()
		log.Info("crypto: noop encryptor (dev mode)")
	}

	// Per-tenant carrier credential store. SHIPPING_SECRET_STORE selects
	// which backend is PRIMARY (where Put writes, and which reference
	// format Get treats as "not a fallback"); it never adds a second,
	// independent selector — see internal/carriersecrets/chain.go.
	//
	//   - "inline" (default, unchanged): NewInlineStore, no GCP/OpenBao
	//     creds needed — keeps local dev working exactly as before.
	//   - "gcpsm" (unchanged behaviour): a ChainStore with
	//     Primary: BackendGCP, UNCACHED — reads gsm:// and inline
	//     references exactly as the old HybridStore did, with no
	//     wrapper of any kind. This is deliberate: merging this task
	//     changes nothing on the default/existing path. A CachingStore
	//     is not merely a performance detail — it would introduce
	//     up-to-60s plaintext credential residency where there is none
	//     today, up-to-60s staleness after a rotation from another
	//     process, and (most significantly) stale-on-error, which would
	//     turn a GCP Secret Manager outage that today surfaces
	//     immediately as an error into one silently masked by a stale
	//     cached value. None of that is acceptable to introduce on a
	//     path nobody asked to change.
	//   - "bao" (new, opt-in): a ChainStore with Primary: BackendBao,
	//     wrapped in a CachingStore. Writes mint bao://; gsm:// and
	//     inline references keep reading exactly as before, so rows
	//     already in GCP Secret Manager keep resolving while new writes
	//     land in OpenBao. The cache is intentionally bao-only: it
	//     arrives bundled with the same deliberate, monitored config
	//     change that switches the backend, rather than riding in
	//     unannounced on "gcpsm" (see above).
	//
	// A real GCP Secret Manager client is required in both "gcpsm" and
	// "bao" modes — a bao-primary chain still has to serve pre-cutover
	// gsm:// rows — so the workload-identity-ADC-and-fallback-to-inline
	// dance below is shared by both. config.Validate already refused to
	// boot with SHIPPING_SECRET_STORE=bao and no OPENBAO_ROLE, no
	// GCP_PROJECT_ID, or a non-"kv" OPENBAO_KV_MOUNT
	// (carriersecrets.BaoPath hardcodes the "kv/" path prefix
	// independently of whatever mount the OpenBao client is configured
	// with, so a mismatch there would otherwise fail every read/write
	// at runtime instead of at boot).
	// The construction itself — the mode switch this comment block
	// describes — lives in internal/carriersecrets.Build, shared with
	// cmd/refund-sweep-cron so the two callers cannot drift the way that
	// produced mark8ly#166 (the cron never got the "bao" mode the API
	// did, because the switch was duplicated instead of shared). Build
	// never calls os.Exit; every failure it can't degrade past comes
	// back as an error, and this is where that decision (exit vs.
	// continue) is made for the API process specifically.
	carrierSecretStore, carrierSecretStoreDegraded, buildErr := carriersecrets.Build(context.Background(), carriersecrets.BuildParams{
		Mode:         cfg.ShippingSecretStore,
		OpenBaoAddr:  cfg.OpenBaoAddr,
		OpenBaoMount: cfg.OpenBaoKVMount,
		OpenBaoRole:  cfg.OpenBaoRole,
		Encryptor:    apiKeyEncryptor,
		Logger:       log,
		Counter:      metrics.CarrierSecretCounter,
	})
	if buildErr != nil {
		log.Error("carriersecrets: build failed",
			"err", buildErr)
		os.Exit(1)
	}
	_ = carrierSecretStoreDegraded // readiness wiring is a downstream concern; flag kept in scope so future health-check hooks can read it.

	managedShipping, managedErr := shipping.NewManagedCatalog(cfg.ManagedShippingConnections, cfg.ManagedShippingSSMPrefix, cfg.ManagedShippingSSMPrefix == "/mark8ly/development")
	if managedErr != nil {
		log.Error("invalid managed shipping configuration", "err", managedErr)
		os.Exit(1)
	}
	shippitSandbox, shippitErr := shipping.NewShippitSandboxCatalog(cfg.ShippitSandboxParameters)
	if shippitErr != nil || (len(shippitSandbox.Parameters()) > 0 && cfg.ShippitSandboxStage != "development") {
		log.Error("invalid Shippit sandbox configuration")
		os.Exit(1)
	}
	shippingParameters := append(managedShipping.Parameters(), shippitSandbox.Parameters()...)
	if len(shippingParameters) > 0 {
		awsCfg, awsErr := awsconfig.LoadDefaultConfig(context.Background())
		if awsErr != nil {
			log.Error("managed shipping AWS initialization failed")
			os.Exit(1)
		}
		carrierSecretStore = carriersecrets.NewParameterReader(carrierSecretStore, ssm.NewFromConfig(awsCfg), shippingParameters)
	}

	carrierSecretStore = carriersecrets.NewSimulationReader(carrierSecretStore, managedShipping.SimulationReferences())
	var shippitConnector, stationConnector shippingconnect.Connector
	target := carriersecrets.CredentialTarget(cfg.StationStage)
	if target != "" && target.Account() == "" {
		log.Error("unknown merchant credential stage")
		os.Exit(1)
	}
	if cfg.ShippitReaderRole != "" || cfg.ShippitProvisionerURL != "" || target != "" || cfg.StationProvisionerURL != "" {
		awsCfg, awsErr := awsconfig.LoadDefaultConfig(context.Background())
		if awsErr != nil {
			log.Error("Shipping AWS initialization failed")
			os.Exit(1)
		}
		if target != "" {
			carrierSecretStore = carriersecrets.NewStationReader(carrierSecretStore, sts.NewFromConfig(awsCfg), target)
		}
		if cfg.StationProvisionerURL != "" {
			remote, remoteErr := shippingconnect.NewRemote(cfg.StationProvisionerURL, awssign.NewTransport(nil, awsCfg.Credentials, "ap-south-1"))
			if remoteErr != nil || target == "" {
				log.Error("invalid ShipStation provisioning configuration")
				os.Exit(1)
			}
			stationConnector = remote
		}
		if cfg.ShippitReaderRole != "" {
			carrierSecretStore = carriersecrets.NewTenantParameterReader(carrierSecretStore, sts.NewFromConfig(awsCfg), cfg.ShippitReaderRole, "ap-south-1", "737498657979", "development")
		}
		if target != "" {
			carrierSecretStore = shippingconnect.NewStripeStore(carrierSecretStore, sts.NewFromConfig(awsCfg), stationConnector, target)
		}
		if cfg.ShippitProvisionerURL != "" {
			remote, remoteErr := shippingconnect.NewRemote(cfg.ShippitProvisionerURL, awssign.NewTransport(nil, awsCfg.Credentials, "ap-south-1"))
			if remoteErr != nil {
				log.Error("invalid Shippit provisioning endpoint")
				os.Exit(1)
			}
			shippitConnector = remote
		}
	}

	// OpenFGA client — read-only per spec §13.1.1.
	// AUTHZ_BACKEND=postgres answers the same model from tenant_members /
	// store_members (internal/authz/pg), so there is no OpenFGA store to discover.
	var fgaClient authz.Client
	if cfg.AuthzBackend == "postgres" {
		sqlDB, err := conn.DB()
		if err != nil {
			log.Error("authz: postgres roles", "err", err)
			os.Exit(1)
		}
		fgaClient = authzpg.New(sqlDB).Admin()
		log.Info("authz: postgres roles")
	} else {
		discoverCtx, discoverCancel := context.WithTimeout(context.Background(), 5*time.Second)
		storeID, err := authz.DiscoverStoreID(discoverCtx, cfg.FGAAPIURL, authz.FGAStoreName)
		discoverCancel()
		if err != nil {
			log.Error("authz: discover store", "err", err, "api_url", cfg.FGAAPIURL)
			os.Exit(1)
		}
		if storeID == "" {
			log.Error("authz: store not found — bring up openfga-seed first",
				"store_name", authz.FGAStoreName, "api_url", cfg.FGAAPIURL)
			os.Exit(1)
		}
		log.Info("authz: discovered openfga store", "store_id", storeID)
		fgaClient, err = authz.New(authz.Config{APIURL: cfg.FGAAPIURL, StoreID: storeID})
		if err != nil {
			log.Error("authz: new client", "err", err)
			os.Exit(1)
		}
	}
	authzMW := authz.NewMiddleware(fgaClient, log)
	if conn != nil {
		// Billing writes need the primary owner, not just the owner role (#1565).
		authzMW.SetPrimaryOwner(func(ctx context.Context, tenantID string) (string, string, error) {
			var row struct{ OwnerUserID, OwnerEmail string }
			err := conn.WithContext(ctx).Raw(
				"SELECT owner_user_id, owner_email FROM platform.tenants WHERE id = ?", tenantID).Scan(&row).Error
			return row.OwnerUserID, row.OwnerEmail, err
		})
	}

	// Coupon wiring — shared between admin and storefront (amendment FIX 9:
	// gormRepository is stateless and Service is read-safe, so one instance
	// serves both modes).
	couponRepo := coupon.NewRepository()
	couponSvc := coupon.NewService(coupon.ServiceConfig{
		DB:     conn,
		Repo:   couponRepo,
		Logger: log,
	})

	// Custom domain service — shared between admin (CRUD) and storefront
	// (domain resolution). Constructed once so both modes use the same repo.
	domainRepo := domain.NewRepository()
	// K8s provisioner — best-effort. Returns nil when not running inside
	// a cluster (local dev); the service handles nil gracefully.
	domainProvisioner, provErr := k8sprov.New(log)
	if provErr != nil {
		log.Warn("k8sprov unavailable", "err", provErr)
	}
	var provIface domain.Provisioner
	if domainProvisioner != nil {
		provIface = k8sprovAdapter{p: domainProvisioner}
	}
	// AWS: CloudFront SaaS Manager instead of cert-manager + Istio.
	ownershipTarget := ""
	if param := os.Getenv("CUSTOM_DOMAINS_PARAM"); param != "" {
		if p, target, err := newCloudFrontDomains(context.Background(), param); err != nil {
			log.Error("custom domains: cloudfront provisioner unavailable; domains will stay pending", "err", err)
		} else {
			provIface = p
			ownershipTarget = target
			log.Info("custom domains: CloudFront configured", "ownership_target", target)
		}
	}
	cnameTarget := cmp.Or(os.Getenv("CUSTOM_DOMAIN_CNAME_TARGET"), "edge.mark8ly.com")
	// Cloudflare auto-DNS client. Hardcoded edge target matches the A
	// record provisioned out of band on edge.mark8ly.com — keep in
	// sync with the manual flow's "Option A" IP.
	cfAPIClient := cfclient.New(cnameTarget, cfclient.WithOwnershipTarget(ownershipTarget))
	// Adapt the carriersecrets.Store onto domain.SecretStore. Same
	// underlying GSM-or-inline plumbing already in use for shipping /
	// payment carrier credentials, just scoped to a different bucket.
	domainSecretStore := domainSecretsAdapter{inner: carrierSecretStore}

	domainSvc := domain.NewService(domain.ServiceConfig{
		DB:          conn,
		Repo:        domainRepo,
		CF:          cfAPIClient,
		Provisioner: provIface,
		Secrets:     domainSecretStore,
		// Derived from the encryption key rather than a new secret so
		// there is nothing extra to deploy; rotating it re-issues every
		// outstanding domain token.
		ChallengeSecret: cfg.EncryptionKey,
		CnameTarget:     cnameTarget,
		OwnershipTarget: ownershipTarget,
		Logger:          log,
	})
	domainStoresRepo := stores.NewRepository(conn)
	domainsHandler := admin.NewDomainsHandler(domainSvc, domainStoresRepo, log)
	// Super-admin (tesserix-home) re-verify + cert-refresh actions over
	// /internal. Mounted in mode.Both and mode.Admin alongside the
	// templates internal handler so the operator UI on tesserix.app can
	// trigger a fresh DNS / cert check without forging a tenant session.
	internalDomainsHandler := admin.NewInternalDomainsHandler(domainSvc, conn, log)

	// Admin wiring — constructed for admin and both modes. The storefront
	// process never mounts the admin group so these dependencies would go
	// unused there.
	var adminDeps admin.Deps
	// ssoLoginHandler is declared at this outer scope for the same reason
	// breakGlassLoginHandler below is: it is BUILT in the admin-mode block,
	// where its dependencies live, and MOUNTED further down on the public
	// group. Building it beside its deps and mounting it beside the other
	// public routes is what keeps both halves readable (#820).
	var ssoLoginHandler *public.SSOLoginHandler
	// breakGlassLoginHandler and breakGlassRateLimiter are declared at this
	// outer scope (not inside the admin-mode block below) because
	// breakGlassRateLimiter must ALSO reach platformadmin.Deps.BreakGlassRateLimiter
	// further down: the login path and the clear-lockout write path
	// (#404, currently unmounted — see BreakGlassRotator/BreakGlassWriter
	// below) share ONE in-memory *breakglass.LoginRateLimiter instance,
	// never two. See the construction site (admin-mode block) for why.
	var breakGlassLoginHandler *admin.BreakGlassLoginHandler
	var breakGlassRateLimiter *breakglass.LoginRateLimiter
	// The composite the CLEAR path uses — in-memory plus durable. Separate
	// from breakGlassRateLimiter because the login path needs the two apart
	// (it prefers the durable count and falls back to the in-memory one),
	// while clear-lockout must hit both or the IP re-locks on its next
	// failure (#846).
	var breakGlassWindowReset *breakglass.CompositeWindow
	// #404's write deps. Declared at this scope for the same reason the
	// limiter is: platformadmin.Register is called far below, and both
	// must reach it from inside the OpenBao-guarded block that builds them.
	var breakGlassRotator *breakglass.Rotator
	var breakGlassWriter platformadmin.BreakGlassWriter
	// delhiveryWebhookHandler is constructed in the admin wiring branch
	// (where shipmentsHandler, apiKeyEncryptor and carrierSecretStore
	// are built) but mounted below inside the engine switch, so declare
	// it at outer scope. Nil-safe — the RegisterPublic call skips the
	// route when it's still nil, so Storefront-only builds don't mount
	// the webhook.
	var delhiveryWebhookHandler *public.DelhiveryWebhookHandler
	var shippitWebhook gin.HandlerFunc
	// taxService is declared at outer scope so the revalidation cron (which
	// runs in both modes) can reference it. Constructed inside the admin
	// branch when the registry + handler dependencies are wired.
	var taxService *tax.Service
	// vendorSvc stays nil in Storefront mode by design — the storefront
	// process does not call product.Create and does not expose the
	// /internal vendor endpoints, so no self-vendor lookup is needed.
	// product.Service.resolveVendorID is nil-safe for exactly this case.
	var vendorSvc *vendor.Service
	// tenantGate (#287) is declared at outer scope so the platformadmin.Register
	// call sites in the mode switch below (which construct the tenant
	// lifecycle handler's invalidator) can see the same instance the admin
	// group's RequireActiveTenant middleware reads from — one process, one
	// cache. Constructed inside the admin wiring branch below; stays nil in
	// Storefront-only builds.
	var tenantGate *tenantgate.Gate
	// brandingSeeder is non-nil only when MARKETPLACE_API_ENABLE_TEST_ROUTES=true.
	// Declared at func scope so the later route-mount block can see it.
	var brandingSeeder *testroutes.BrandingSeeder
	// migrationHandler is constructed in the admin wiring branch but its
	// CSM-review route is mounted on the /internal group inside both
	// engine-switch cases below, so declare it at outer scope (same
	// reason as brandingSeeder above).
	var migrationHandler *migration.Handler
	// migrationRepo is hoisted for the same reason as migrationHandler: the
	// inbox action executor (#281a) is built in both engine-switch cases
	// below, outside the admin wiring branch that constructs it.
	var migrationRepo *migration.Repository
	// customerEraser is hoisted for the same reason: the erasure inbox action
	// (#259) is built in both engine-switch cases below. It is an INTERFACE,
	// not a *customererasure.Executor, so the "no database" case stays an
	// untyped nil that inboxActionExecutors can actually test.
	var customerEraser platformadmin.CustomerEraser
	// downgradeCron is non-nil only when STRIPE_BILLING_SECRET_KEY is set.
	// Declared at func scope so the cron-start block below the admin-mode
	// block can reference it.
	var downgradeCron *planchange.DowngradeRecheckCron
	// billingStripeClient is hoisted to func scope so the P11 lifecycle crons
	// (registered outside the admin-mode block) can reference it for the
	// hard-delete runner's Stripe customer deletion step.
	var billingStripeClient *billingstripe.Client
	// In-process replacements for GKE's tracking-sync and refund-sweep CronJobs
	// (IN_PROCESS_SWEEPS, AWS only). Set in the admin wiring, run by the scheduler.
	var trackingSync func(context.Context) admin.SyncSummary
	var refundSweep func(context.Context) (int, error)
	// Renews Connect with Square tokens; set in the admin wiring when Square is on.
	var squareTokenSweep func(context.Context) (int, error)

	// tenantDiscountSvc is hoisted for the same reason and one more: it is
	// used at two different depths — the trial subscription-creation path
	// inside the admin-mode block (#660 T6) and
	// the platform-admin route wiring far below it — and constructing it
	// twice would give the fan-out and the creation hook different services.
	var tenantDiscountSvc *tenantdiscount.Service

	// wlAppCredsSvc is hoisted so both admin route registration (constructs
	// AppCredentialsHandler + AppAddOnHandler) and the white-label lifecycle
	// cron (constructs Advancer) share a single appcreds.Service instance.
	// Assigned inside the admin-mode block; lifecycle cron below guards on
	// nil for MODE=storefront so the storefront pod doesn't need credstore.
	var wlAppCredsSvc *appcredspkg.Service

	// auditEmitter is the async audit-log writer. Init runs unconditionally
	// because both admin AND storefront emit (e.g. storefront checkout
	// fires order.created, signup fires customer.signed_up). Previously
	// this was init'd inside the admin-mode block, which meant the
	// storefront pod (MODE=storefront) ran with auditEmitter == nil and
	// silently dropped every storefront event.
	auditRepo := audit.NewRepository()
	auditEmitter, err := audit.NewEmitter(audit.EmitterConfig{
		DB:     conn,
		Repo:   auditRepo,
		Logger: log,
	})
	if err != nil {
		log.Error("audit: new emitter", "err", err)
		os.Exit(1)
	}

	// Settings S5 — Notifications. Constructed early so both admin and
	// storefront modes can share a single service instance: storefront
	// checkout + review submission emit merchant notifications via this
	// service, while admin exposes the CRUD endpoints.
	// Merchant device push (mobile-admin): every in-app notification also
	// fans out to the store's admin devices. Publishing to Pub/Sub keeps the
	// notification write decoupled from push delivery. Disabled (in-app only)
	// when project/topic are unset. Typed-nil trap avoided by keeping a real
	// nil interface until a publisher is actually built.
	var pushPublisher notification.PushPublisher
	if cfg.GCPProjectID != "" && cfg.PushEventsTopic != "" {
		if pub, err := pushevents.NewPublisher(context.Background(), cfg.GCPProjectID, cfg.PushEventsTopic, log); err != nil {
			log.Error("push events publisher init failed; merchant push disabled", "error", err)
		} else {
			pushPublisher = pub
			defer pub.Close()
		}
	} else {
		// AWS: no Pub/Sub. Queue in merchant_push_outbox; the Backend task
		// (RUN_WORKERS=true) delivers it, see the outbox worker below.
		pushPublisher = push.NewOutboxPublisher(conn, log)
	}

	// Shared outbound email transport — every mailer below (ticket,
	// orderdoc, shipping label, gift card, campaign) sends through this
	// one Sender. EMAIL_PRIMARY_PROVIDER orders the provider chain; every
	// other configured provider is an always-on per-message fallback. When
	// no API key is configured it degrades to a log-only sender so
	// local/dev still exercises the full dispatch path without a provider
	// account. New providers plug in here: add the key to this map after
	// registering the adapter in internal/email/providers.go.
	keys := map[string]string{
		email.ProviderSendGrid: cfg.SendGridAPIKey,
		email.ProviderResend:   cfg.ResendAPIKey,
	}
	var emailSender email.Sender
	if cfg.EmailPrimaryProvider == email.ProviderSES {
		// AWS: the task or function role sends through SES; every keyed
		// provider (Resend) is its per-message fallback.
		sesSender, err := newSESEmail(context.Background())
		if err != nil {
			log.Error("email: ses client", "err", err)
			os.Exit(1)
		}
		emailSender = email.NewFromConfig(keys, "", log, sesSender)
	} else {
		emailSender = email.NewFromConfig(keys, cfg.EmailPrimaryProvider, log)
	}

	// Development: only allowlisted recipients (it carries a copy of prod data).
	emailSender = email.WithAllowlist(emailSender, email.ParseAllowlist(os.Getenv("EMAIL_RECIPIENT_ALLOWLIST")), log)

	// Wrap the transport so every outbound email is recorded (#348A). One
	// wrap, here, is what makes coverage complete: a mailer cannot opt out of
	// being logged without opting out of sending. Everything below — the
	// template client, ticket, giftcard, orderdoc, shipping-label and campaign
	// mailers — receives the wrapped sender without knowing it exists.
	//
	// A nil conn leaves the sender unwrapped rather than nil-panicking on the
	// first send: mail without a log beats no mail.
	if conn != nil {
		emailSender = emaillog.NewSender(emailSender, conn, log)
	}

	// billingEmailClient is the production email.Client. Before #381 the only
	// implementation was the no-op logger, wired at three sites below, so no
	// merchant had ever received a dunning notice, trial reminder,
	// payment-action reminder, win-back promo or trial-billed confirmation.
	// One instance shared by all three, so failover and attribution are
	// identical wherever billing mail originates.
	billingEmailClient := email.NewTemplateClient(templateLoader, emailSender, cfg.EmailFrom, log)

	notificationRepo := notification.NewRepository()
	notificationSvc := notification.NewService(notification.ServiceConfig{
		DB:     conn,
		Repo:   notificationRepo,
		Logger: log,
		Pusher: pushPublisher,
		// A nil *analytics.Client is a valid no-op tracker (Capture is nil-safe).
		Tracker: analytics.New(cfg.PostHogKey, cfg.PostHogHost, cfg.PostHogEnvironment, log),
		// New orders are also emailed: many sellers never install the app.
		Mailer: merchantmail.NewNewOrderMailer(conn, billingEmailClient, cfg.AdminBaseURLTemplate, log),
	})

	// Dashboard D2 — Tickets. Hoisted for the same reason as the
	// notification service: the storefront /support/tickets endpoint
	// needs to create tickets via this service, and the admin dashboard
	// reads them through the same service instance.
	// Ticket emails (customer-facing) ride the shared transport.
	// publicHost is the storefront origin the deep link in the email
	// points to (e.g. https://mystore.mark8ly.com). In a multi-store
	// deployment we'd compute it per-store; for now the env var is
	// sufficient as we only have one storefront brand per cluster.
	ticketNotifier := ticket.NewEmailNotifier(
		emailSender, cfg.EmailFrom, cfg.PublicStorefrontHost, log,
	).WithStoreIdentity(storeidentity.NewDBLoader(conn))
	// ticketRepo is hoisted so the platformadmin.Register call sites below
	// (mode.Both and mode.Admin) can both wire the same #329 cross-store
	// ticket read without constructing a second, redundant repository.
	ticketRepo := ticket.NewRepository()
	ticketSvc := ticket.NewService(ticket.ServiceConfig{
		DB:       conn,
		Repo:     ticketRepo,
		Logger:   log,
		Notifier: ticketNotifier,
	})
	// Feature requests go where assisted-setup notices go: its own webhook, else the support notices one.
	featureHook := cfg.AssistedOnboardingSlackWebhookURL
	if featureHook == "" {
		featureHook = os.Getenv("SLACK_WEBHOOK_URL")
	}
	if hook := featureHook; hook != "" {
		if post, perr := slack.NewPoster(hook, nil); perr != nil {
			log.Error("feature requests: slack webhook invalid, notices disabled", "err", perr)
		} else {
			stage := os.Getenv("ASSISTED_ONBOARDING_STAGE")
			if os.Getenv(platformauth.EnvFederationRoleARN) != "" {
				stage = "production"
			}
			ticketSvc.WithFeatureNotifier(ticket.NewSlackFeatureNotifier(post, stage))
		}
	}

	// Hoisted out of the admin block below so the CSV dispatcher, which is
	// wired much further down, can reach them. Both stay nil outside admin
	// mode, and csvStore stays nil when no bucket is configured.
	var csvStore csvjob.ObjectStore
	var assistedSvc *assistedonboarding.Service
	// Set only on the AI setup worker Lambda; serves POST /events.
	var aiWorker http.Handler
	// adminRouter is set once the admin engine exists; AI setup calls it in process.
	adminRouter := &lateHandler{}
	var csvProductSvc csvjob.ProductCreator

	if m == mode.Admin || m == mode.Both {
		productRepo := product.NewRepository(conn)
		categoryRepo := category.NewRepository(conn)
		outboxRepo := outbox.NewRepository(conn)
		storesRepo := stores.NewRepository(conn)

		// Media uploader — real GCS when MARKETPLACE_GCS_BUCKET is set,
		// FakeUploader otherwise so `make dev` works without credentials.
		var uploader media.Uploader
		var gcsClient *storage.Client
		if mediaBucket != "" && s3Client != nil {
			uploader = media.NewS3Uploader(s3Client, s3Presign, mediaBucket)
			log.Info("media: using S3 uploader", "bucket", mediaBucket)
		} else if mediaBucket != "" {
			gcsCtx, gcsCancel := context.WithTimeout(context.Background(), 5*time.Second)
			sc, err := storage.NewClient(gcsCtx)
			gcsCancel()
			if err != nil {
				log.Error("media: gcs client", "err", err)
				os.Exit(1)
			}
			gcsClient = sc
			if cfg.GCSSignerSAEmail != "" {
				signCtx, signCancel := context.WithTimeout(context.Background(), 5*time.Second)
				gcsUploader, err := media.NewGCSUploaderWithIAMSigner(signCtx, sc, mediaBucket, cfg.GCSSignerSAEmail)
				signCancel()
				if err != nil {
					log.Error("media: gcs iam signer", "err", err)
					os.Exit(1)
				}
				uploader = gcsUploader
				log.Info("media: using real GCS uploader with IAM signer",
					"bucket", mediaBucket, "signer", cfg.GCSSignerSAEmail)
			} else {
				uploader = media.NewGCSUploader(sc, mediaBucket)
				log.Info("media: using real GCS uploader", "bucket", mediaBucket)
			}
		} else {
			uploader = media.NewFakeUploader()
			log.Info("media: using fake uploader (MARKETPLACE_GCS_BUCKET is empty)")
		}

		// Object reaping for tenant purge (#961) across BOTH buckets
		// (#980). The uploader doubles as the deleter; the fake
		// implements it too, so dev wiring is identical and a test can
		// assert on it.
		//
		// Two targets, each declaring the prefixes that live in its own
		// bucket. The artwork target is what #980 was about: without it
		// a purge deleted the rows naming a buyer's photograph and left
		// the photograph itself in the private bucket, with the 72h
		// sweeper's reach removed along with the rows. Routing is by
		// prefix precisely because a delete issued at the wrong bucket
		// SUCCEEDS — GCS treats a missing object as already gone — so
		// the mistake reports Deleted and leaves the object behind.
		//
		// No targets at all keeps a purge SQL-only and makes it report
		// every reference as skipped rather than showing a clean zero.
		var reapTargets []blobreap.Target
		if d, ok := uploader.(media.Deleter); ok && mediaBucket != "" {
			reapTargets = append(reapTargets, blobreap.Target{
				Bucket:   mediaBucket,
				Deleter:  d,
				Prefixes: media.ProductPrefixes,
			})
		}
		if privateArtworkUploader != nil {
			if d, ok := privateArtworkUploader.(media.Deleter); ok {
				reapTargets = append(reapTargets, blobreap.Target{
					Bucket:   privateMediaBucket,
					Deleter:  d,
					Prefixes: media.ArtworkPrefixes,
				})
			} else {
				log.Warn("tenantpurge: private artwork uploader cannot delete — buyer artwork will outlive a purge",
					"bucket", privateMediaBucket)
			}
		}
		if len(reapTargets) > 0 {
			purgeReaper = blobreap.NewTargets(conn, log, reapTargets...)
			log.Info("tenantpurge: object reaping enabled", "buckets", purgeReaper.Buckets())
		} else {
			log.Warn("tenantpurge: no GCS bucket — rows will be purged but objects will not")
		}
		if privateArtworkUploader == nil && mediaBucket != "" {
			// Worth saying out loud: artwork references will be collected
			// and then reported as not-ours, which is correct but is not
			// the same as "there was none".
			log.Warn("tenantpurge: no private artwork bucket — buyer artwork cannot be reaped")
		}

		// Platform client — real HTTP client when MARKETPLACE_PLATFORM_API_URL
		// is set, stub otherwise.
		var platformClient stores.Client
		if cfg.PlatformAPIURL != "" {
			platformClient = stores.NewHTTPClient(cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
			log.Info("stores: using real platform-api client", "url", cfg.PlatformAPIURL)
		} else {
			platformClient = stubPlatformClient{}
			log.Info("stores: using stub platform client (MARKETPLACE_PLATFORM_API_URL is empty)")
		}

		// Vendor service — constructed here so productSvc can reference it
		// as a SelfVendorLookup. The handler is wired later once vendorSvc
		// is set on the outer var.
		vendorSvc = vendor.NewService(vendor.NewRepository(conn))

		productSvc := product.NewService(product.Config{
			DB:                 conn,
			Repo:               productRepo,
			StoresRepo:         storesRepo,
			OutboxRepo:         outboxRepo,
			Uploader:           uploader,
			Logger:             log,
			MediaPublicBaseURL: cfg.MediaPublicBaseURL,
			MediaCacheControl:  cfg.MediaCacheControl,
			VendorLookup:       vendorSvc,
		})
		categorySvc := category.NewService(category.Config{
			DB:         conn,
			Repo:       categoryRepo,
			OutboxRepo: outboxRepo,
			Logger:     log,
		})
		storeFlight := &singleflight.Group{}
		storeMW := stores.StoreMiddleware(stores.MiddlewareConfig{
			Repo:   storesRepo,
			Client: platformClient,
			Logger: log,
			Flight: storeFlight,
		})
		productHandler := admin.NewProductHandler(productSvc, categoryRepo, log)
		categoryHandler := admin.NewCategoryHandler(categorySvc, categoryRepo, log)
		variantHandler := admin.NewVariantHandler(productSvc, log).WithAudit(auditEmitter)
		mediaHandler := admin.NewMediaHandler(productSvc, uploader, log)
		personalisationHandler := admin.NewPersonalisationHandler(productSvc, log)

		// Merchant access to buyer artwork on an order (#968).
		//
		// Nil unless the private bucket is configured AND its uploader can
		// sign reads. The type assertion is not defensive noise: the fake
		// uploader used by `make dev` does not sign, and handing the
		// handler a signer-less uploader would make it 500 on every
		// download instead of returning the honest 501 the nil path gives.
		var orderPersonalisationHandler *admin.OrderPersonalisationHandler
		if privateArtworkUploader != nil {
			if signer, ok := privateArtworkUploader.(media.SignedReadURLGenerator); ok {
				orderPersonalisationHandler = admin.
					NewOrderPersonalisationHandler(conn, signer, log).
					WithAudit(auditEmitter)
				log.Info("order artwork: merchant downloads enabled",
					"bucket", privateMediaBucket)
			} else {
				log.Warn("order artwork: private uploader cannot sign reads — merchant downloads disabled")
			}
		}

		// Orders slice 1 wiring (M2/M4).
		orderRepo := order.NewRepository()
		returnRepo := order.NewReturnRepository()
		abandonedCartRepo := order.NewAbandonedCartRepository()
		orderSvc := order.NewService(conn, orderRepo, outboxRepo)
		returnSvc := order.NewReturnService(conn, returnRepo, orderRepo, orderSvc, outboxRepo)
		abandonedCartSvc := order.NewAbandonedCartService(conn, abandonedCartRepo, outboxRepo)
		// Refund coordinator — the single place that moves real money via
		// the payment gateway. Gated by REFUND_GATEWAY_ENABLED so refunds
		// stay a hard error (not a silent no-op) until the gateway wiring
		// is verified in an environment; Task 13 documents the flag and
		// reuses refundCoordinator for the other refund-triggering flows
		// (returns, paid cancels).
		refundGatewayEnabled := os.Getenv("REFUND_GATEWAY_ENABLED") == "true"
		paymentSvc := payment.NewService(payment.NewRepository(conn))
		refundResolver := orderrefund.NewResolver(conn).WithSecretStore(carrierSecretStore).WithEncryptor(apiKeyEncryptor).WithStripePlatformKey(cfg.StripeConnectSecretKey)
		refundCoordinator := orderrefund.NewCoordinator(conn, refundResolver, paymentSvc, orderSvc, orderRepo, refundGatewayEnabled).WithLogger(log)
		log.Info("refund coordinator wired (admin)", "gateway_enabled", refundGatewayEnabled)
		// Order document mailer — invoice on accept, receipt on delivery.
		// Built up here because both OrdersHandler and ShipmentsHandler need
		// it. Provider selection (SendGrid → Resend → log-only) already
		// happened once in emailSender, so no per-mailer branching here.
		orderDocMailer := orderdoc.NewDocumentMailer(emailSender, cfg.EmailFrom, log).WithLoader(templateLoader)
		// Wire the storefront PDF fetcher so invoice + receipt
		// emails carry the rendered PDF as an attachment instead
		// of asking the buyer to click through to download.
		if pf := orderdoc.NewHTTPStorefrontPDFFetcher(cfg.StorefrontBaseURLTemplate, cfg.InternalAuthSecret); pf != nil {
			orderDocMailer = orderDocMailer.WithStorefrontPDFFetcher(pf)
		}
		orderDocBrandingSvc := branding.NewService(branding.ServiceConfig{
			DB:     conn,
			Repo:   branding.NewRepository(),
			Logger: log,
		})
		orderDocSvc := orderdoc.NewService(conn, orderDocMailer, orderRepo, orderDocBrandingSvc, cfg.StorefrontBaseURLTemplate).
			WithLogger(log)

		ordersHandler := admin.NewOrdersHandler(conn, orderSvc, orderRepo, orderDocSvc, log).
			WithRefunds(refundCoordinator)
		// In-store sales (#1103). Tax at the counter reuses checkout's tax
		// path (TaxJar credential, seller region); only QuoteCounterTax is
		// called on this handler, so it needs no coupon or gift-card service.
		counterTax := storefront.NewCheckoutExtHandler(conn, orderSvc, nil, nil, apiKeyEncryptor, log).
			WithSecretStore(carrierSecretStore)
		inStoreHandler := admin.NewInStoreHandler(conn,
			instore.NewService(conn, orderSvc, stockhold.NewRepository(), counterTax), fgaClient, log).
			WithReceipts(instore.NewReceiptService(conn, orderDocSvc, cfg.StorefrontBaseURLTemplate)).
			WithRefunds(instore.NewRefundService(conn))
		returnsHandler := admin.NewReturnsHandler(conn, returnSvc, returnRepo, orderRepo, orderSvc, log).
			WithRefunds(refundCoordinator).
			WithDocMailer(orderDocSvc)
		abandonedCartsHandler := admin.NewAbandonedCartsHandler(abandonedCartSvc, log)

		storesHandler := admin.NewStoresHandler(storesRepo, log)
		bulkHandler := admin.NewBulkHandler(productSvc, fgaClient, log)

		// CSV import/export wiring (M7e).
		csvRepo := csvjob.NewRepository(conn)
		csvSvc := csvjob.NewService(csvRepo, log)
		exportRepo := product.NewExportRepository(conn)
		// The same GCS bucket backs media. Without one, Submit refuses
		// rather than queueing a job whose CSV was never stored — the
		// failure mode that made import look functional and do nothing
		// (#897).
		// On S3 the CSVs go in the private bucket; the public one is behind the CDN.
		switch {
		case s3Client != nil && privateMediaBucket != "":
			csvStore = csvjob.NewS3Store(s3Client, privateMediaBucket)
		case gcsClient != nil:
			csvStore = csvjob.NewGCSStore(gcsClient, mediaBucket)
		default:
			log.Warn("csvjob: no object storage configured, CSV import is disabled")
		}
		csvProductSvc = productSvc
		var csvUploader admin.CSVUploader
		if csvStore != nil {
			csvUploader = csvStore
		}
		csvImportsHandler := admin.NewCSVImportsHandler(csvSvc, exportRepo, csvUploader, log)

		// Assisted onboarding stores merchant files in the PRIVATE bucket only; no bucket, no feature.
		var assistedHandler *admin.AssistedOnboardingHandler
		if store, ok := privateArtworkUploader.(assistedonboarding.ObjectStore); ok && privateMediaBucket != "" {
			var notifier assistedonboarding.Notifier
			var aiAlerts aisetup.SlackAlerts
			// Defaults to the support-channel notices webhook production already provides.
			hook := cfg.AssistedOnboardingSlackWebhookURL
			if hook == "" {
				hook = os.Getenv("SLACK_WEBHOOK_URL")
			}
			if hook != "" {
				if post, perr := slack.NewPoster(hook, nil); perr != nil {
					log.Error("assisted onboarding: slack webhook invalid, notices disabled", "err", perr)
				} else {
					stage := os.Getenv("ASSISTED_ONBOARDING_STAGE")
					if os.Getenv(platformauth.EnvFederationRoleARN) != "" {
						stage = "production"
					}
					notifier = assistedonboarding.NewSlackNotifier(post, stage)
					aiAlerts = aisetup.SlackAlerts{Post: post, Stage: stage}
				}
			}
			assistedSvc = assistedonboarding.NewService(assistedonboarding.NewRepository(conn), store, notifier, log).
				WithOwnerMail(merchantmail.NewAssistedSetupMailer(conn, billingEmailClient, cfg.AdminBaseURLTemplate, log))
			assistedHandler = admin.NewAssistedOnboardingHandler(assistedSvc, log)
			if cfg.AISetupEnabled {
				gw := aigateway.Config{BaseURL: cfg.AgentGatewayURL, TokenURL: cfg.AgentGatewayTokenURL, Model: cfg.AgentGatewayModel,
					ClientID: cfg.AgentGatewayClientID, ClientSecret: cfg.AgentGatewayClientSecret}
				if cfg.AgentGatewayClient != "" {
					id, secret, cerr := aisetup.GatewayClient(cfg.AgentGatewayClient)
					if cerr != nil {
						log.Error("ai setup: agent gateway client secret is malformed", "err", cerr)
						os.Exit(1)
					}
					gw.ClientID, gw.ClientSecret = id, secret
				}
				// Only a process that runs stages calls the gateway: the worker, or a local process.
				if cfg.AISetupWorker || cfg.AISetupQueueURL == "" {
					if err := gw.Check(); err != nil {
						log.Error("ai setup: AI_SETUP_ENABLED but the agent gateway is not configured", "err", err)
						os.Exit(1)
					}
				}
				if cfg.AISetupQueueURL == "" {
					if err := aisetup.LocalJobsAllowed(os.Getenv); err != nil {
						log.Error("ai setup: AI_SETUP_QUEUE_URL is required on this runtime", "err", err)
						os.Exit(1)
					}
				}
				uploads := &http.Client{Timeout: 2 * time.Minute}
				runner := aisetup.NewRunner(assistedonboarding.NewRepository(conn), store, aigateway.New(gw), func(r assistedonboarding.Request) onboard.Caller {
					// In process through the admin router, as the seller who started the run.
					return &aisetup.RouterCaller{Handler: adminRouter, Base: "/api/v1/admin/stores/" + r.StoreID + "/",
						Secret: cfg.InternalAuthSecret, UserID: r.ConsentBy, TenantID: r.TenantID, HTTP: uploads, Sleep: time.Sleep}
				}, log).WithMail(merchantmail.NewAssistedSetupMailer(conn, billingEmailClient, cfg.AdminBaseURLTemplate, log)).WithAlerts(aiAlerts)
				if cfg.AISetupQueueURL != "" {
					awsCfg, aerr := awsconfig.LoadDefaultConfig(context.Background())
					if aerr != nil {
						log.Error("ai setup: aws config for the stage queue", "err", aerr)
						os.Exit(1)
					}
					runner.WithJobs(&aisetup.QueueJobs{SQS: sqs.NewFromConfig(awsCfg), URL: cfg.AISetupQueueURL})
				} else {
					// shortcut: stages run in this process, so a restart mid-stage leaves the run stuck; local only.
					runner.WithJobs(&aisetup.LocalJobs{Runner: runner, Log: log})
				}
				if cfg.AISetupWorker {
					aiWorker = aisetup.EventsHandler(runner, log)
				}
				assistedHandler.WithAI(runner)
				log.Info("ai setup: enabled", "gateway", cfg.AgentGatewayURL)
			}
		} else {
			log.Warn("assisted onboarding: no private bucket configured, feature disabled")
		}

		// Settings handlers (P5a).
		countryRepoAdmin := country.NewRepository(conn)
		paymentSettingsHandler := admin.NewPaymentSettingsHandler(conn, countryRepoAdmin, apiKeyEncryptor, log).
			WithSecretStore(carrierSecretStore).
			// Registers the store's Stripe webhook on save so a merchant
			// can receive payment updates before accepting checkout.
			WithStripeWebhookProvisioner(stripewebhook.New(), cfg.PublicAPIBaseURL).
			// Admins may change payments too, so the owner hears about every change.
			WithOwnerAlerts(billingEmailClient, cfg.AdminBaseURLTemplate)
		// The OAuth redirect lands on the canonical admin host of this stage's
		// base domain (WEBAUTHN_RP_ID is that base on every AWS stage).
		if cfg.StripeConnectEnabled() && cfg.WebAuthnRPID != "" {
			paymentSettingsHandler.WithStripeConnect(admin.StripeConnectConfig{
				ClientID:    cfg.StripeConnectClientID,
				PlatformKey: cfg.StripeConnectSecretKey,
				StateKey:    admin.ConnectStateKey([]byte(cfg.SessionEncryptKey)),
				RedirectURL: "https://admin." + cfg.WebAuthnRPID + "/payments/stripe/callback",
			})
		}
		// Connect with Square. The redirect URL is registered in the Square app
		// (https://admin.<base>/payments/square/callback), not sent.
		if cfg.SquareConnectEnabled() {
			paymentSettingsHandler.WithSquareConnect(admin.SquareConnectConfig{
				OAuth:    payment.SquareOAuth{AppID: cfg.SquareAppID, AppSecret: cfg.SquareAppSecret},
				StateKey: admin.ConnectStateKey([]byte(cfg.SessionEncryptKey)),
			})
			squareTokenSweep = func(ctx context.Context) (int, error) { return paymentSettingsHandler.RefreshSquareTokens(ctx, 200) }
		}
		shippingSettingsHandler := admin.NewShippingSettingsHandler(conn, countryRepoAdmin, apiKeyEncryptor, log).
			WithShippitSandbox(shippitSandbox).
			WithShippitConnector(shippitConnector, cfg.ShippitStoreID).
			WithStationConnector(stationConnector, target).
			WithManagedShipping(managedShipping).
			WithManualDelivery(cfg.ManualDelivery).
			WithSecretStore(carrierSecretStore)
		shippingRepo := shipping.WithManagedAccounts(shipping.NewRepository(conn), conn, managedShipping)
		shippingService := shipping.NewShippingService(shippingRepo)
		// Label email rides the shared transport; the log-only fallback
		// now lives inside emailSender, so local dev still exercises the
		// dispatch path and the admin UI sees a 200 instead of a 503.
		labelMailer := shipping.NewEmailLabelMailer(emailSender, cfg.EmailFrom, log)
		shipmentsHandler := admin.NewShipmentsHandler(conn, shippingService, shippingRepo, orderDocSvc, log).
			WithManualDelivery(cfg.ManualDelivery).
			WithEncryptor(apiKeyEncryptor).
			WithSecretStore(carrierSecretStore).
			WithLabelMailer(labelMailer).
			WithOrderService(orderSvc).
			WithDelivery(delivery.NewService(conn).WithManualDelivery(cfg.ManualDelivery))

		// Shipment-cancel executor — resolves + executes the carrier action
		// when an order is fully refunded or cancelled. Reuses the shipments
		// handler's carrier-resolution path so credential decryption is not
		// duplicated. Fired best-effort from the refund coordinator (full
		// refunds), the orders Cancel handler (non-paid cancels), and the
		// manual per-shipment endpoint.
		// REVERSE_PICKUP_ENABLED gates the Phase 3 delivered-shipment reverse
		// pickup (creates a live courier dispatch; payload not yet live-verified).
		// Default off, mirroring REFUND_GATEWAY_ENABLED — delivered shipments
		// record `unsupported` until this is flipped on after verification.
		reversePickupEnabled := os.Getenv("REVERSE_PICKUP_ENABLED") == "true"
		shipmentCanceller := shipmentcancel.NewExecutor(shippingRepo, shipmentsHandler.CarrierForStore, log).
			WithReversePickup(reversePickupEnabled).
			WithFulfilmentReopener(func(ctx context.Context, orderID uuid.UUID) error {
				var shipped int64
				if err := conn.WithContext(ctx).Table("order_allocations").
					Where("order_id = ? AND shipment_id IS NOT NULL", orderID).
					Count(&shipped).Error; err != nil {
					return err
				}
				return orderSvc.ReopenFulfillment(ctx, nil, orderID, shipped > 0)
			})
		log.Info("shipment-cancel executor wired", "reverse_pickup_enabled", reversePickupEnabled)
		shipmentsHandler = shipmentsHandler.WithCanceller(shipmentCanceller)

		// Production hook wraps the executor call in a detached goroutine so a
		// slow carrier never blocks the refund/cancel response; the executor is
		// already best-effort and never errors back.
		cancelShipmentsAsync := func(_ context.Context, orderID uuid.UUID) {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				shipmentCanceller.CancelForOrder(ctx, orderID)
			}()
		}
		refundCoordinator = refundCoordinator.WithShipmentCanceller(cancelShipmentsAsync)
		if !cfg.ManualDelivery {
			trackingSync = shipmentsHandler.RunTrackingSync
			if cfg.ShippitStoreID != "" && shippitConnector != nil {
				shippitWebhook = shippingSettingsHandler.ShippitWebhook(shipmentsHandler)
			}
		}
		// enabled=true like cmd/refund-sweep-cron: the sweep is the recovery path
		// for the REFUND_GATEWAY_ENABLED kill switch.
		sweepCoord := orderrefund.NewCoordinator(conn, refundResolver, paymentSvc, orderSvc, orderRepo, true).WithLogger(log)
		refundSweep = func(ctx context.Context) (int, error) { return sweepCoord.ResumePending(ctx, 5*time.Minute, 200) }
		ordersHandler = ordersHandler.WithShipmentCanceller(cancelShipmentsAsync)

		// Public Delhivery webhook receiver — same carrier-secret resolution
		// path as the shipments admin handler, wired to the admin handler's
		// AdvanceShipmentFromTracking so push-updates and poller-updates
		// produce identical order_events rows.
		delhiveryWebhookHandler = public.NewDelhiveryWebhookHandler(conn, shippingRepo, log).
			WithManualDelivery(cfg.ManualDelivery).
			WithEncryptor(apiKeyEncryptor).
			WithSecretStore(carrierSecretStore).
			WithAdvance(shipmentsHandler.AdvanceShipmentFromTracking)
		taxSettingsHandler := admin.NewTaxSettingsHandler(conn, countryRepoAdmin, apiKeyEncryptor, log).
			WithSecretStore(carrierSecretStore)
		settingsMetaHandler := admin.NewSettingsMetaHandler(countryRepoAdmin, log).WithEasyship(stationConnector != nil, target.Mode()).WithShippitManualSetup(shippitConnector != nil, cfg.ShippitStoreID).WithManualDelivery(cfg.ManualDelivery)

		// Coupon handler (Marketing M1).
		couponHandler := admin.NewCouponHandler(couponSvc, log)

		// Outbound webhooks admin API (#562 task 7). Its own SubscriptionRepo/
		// DeliveryRepo/Sender instances, separate from the dispatcher and
		// delivery worker wired further below — both sets are stateless
		// wrappers over the same conn/ssrfguard, so nothing needs sharing
		// between the HTTP surface and the background loops.
		webhooksGuard := ssrfguard.New(nil)
		// The shared planResolver (B2) is constructed further down, after
		// subscriptionRepo. PlanResolver is stateless — just a *gorm.DB and
		// a subscription.Repository — so building a second one here costs
		// nothing and keeps the per-store webhook subscription cap (#586)
		// an explicit, non-nil constructor argument rather than a setter
		// that could be forgotten.
		webhooksPlanResolver := plangate.NewPlanResolver(conn, subscription.NewRepository())
		webhooksHandler := admin.NewWebhooksHandler(
			webhook.NewSubscriptionRepo(conn),
			webhook.NewDeliveryRepo(conn),
			webhooksGuard,
			webhook.NewSender(webhooksGuard, nil),
			webhooksPlanResolver,
			log,
		)

		// Gift cards — Marketing M2.
		giftCardRepo := giftcard.NewRepository()
		// Delivery email rides the shared transport (log-only in dev).
		// Theme loader pulls the merchant's branding + storefront URL so
		// the email matches the store, not the platform.
		giftCardMailer := giftcard.NewDeliveryMailer(emailSender, cfg.EmailFrom, log).WithLoader(templateLoader)
		giftCardBrandingSvc := branding.NewService(branding.ServiceConfig{
			DB:     conn,
			Repo:   branding.NewRepository(),
			Logger: log,
		})
		giftCardThemeLoader := giftcard.NewStoreThemeLoader(conn, giftCardBrandingSvc, cfg.StorefrontBaseURLTemplate)
		giftCardSvc := giftcard.NewServiceWithMailer(conn, giftCardRepo, giftCardMailer, giftCardThemeLoader, log)
		giftCardHandler := admin.NewGiftCardHandler(giftCardSvc, fgaClient, log)

		// Loyalty M3 wiring.
		loyaltyRepo := loyalty.NewRepository()
		loyaltySvc := loyalty.NewService(conn, loyaltyRepo, log)
		loyaltyHandler := admin.NewLoyaltyHandler(loyaltySvc, log)

		// Campaign wiring (Marketing M4).
		campaignRepo := campaign.NewRepository(conn)
		segmentEngine := campaign.NewSegmentEngine(conn)
		campaignSvc := campaign.NewService(campaign.ServiceConfig{
			DB:            conn,
			Repo:          campaignRepo,
			SegmentEngine: segmentEngine,
			Logger:        log,
		})
		// P9 — campaign budget gate + concurrency slot.
		// Redis is optional: if REDIS_URL is unset, advisory-lock fallback is used.
		campaignBudgetSvc := campaignbudget.NewService(conn)
		campaignbudget.MustRegisterMetrics(prometheus.DefaultRegisterer)
		campaignSlotAcquirer := concurrency.NewAdvisoryLockAcquirer(conn)
		campaignHandler := admin.NewCampaignHandler(campaignSvc, campaignRepo, log).
			WithBudgetGate(campaignBudgetSvc, campaignSlotAcquirer)
		segmentHandler := admin.NewSegmentHandler(campaignSvc, log)

		// Customers C2 wiring.
		customerRepo := customer.NewRepository(conn)
		customersHandler := admin.NewCustomersHandler(customerRepo, log)

		// Reviews C3 wiring.
		reviewRepoAdmin := review.NewRepository(conn)
		reviewsHandler := admin.NewReviewsHandler(reviewRepoAdmin, log)

		// Settings S1 — Account & Security.
		userProfileRepo := userprofile.NewRepository(conn)
		accountHandler := admin.NewAccountHandler(userProfileRepo, cfg.AuthBFFURL, cfg.InternalAuthSecret, log)
		accountHandler.SetUploader(uploader)
		// First-seed of the merchant's display name (#790). Wired here,
		// unconditionally, rather than inside a verifier-specific closure:
		// /admin/account runs behind header-trust auth, so it is reached
		// on every deployment regardless of which bearer verifier the
		// mobile routes selected. Nil-safe by construction — an unset
		// AUTH_BFF_URL or internal secret just means blank names, exactly
		// as before this was wired at all.
		accountHandler.SetDisplayNames(
			displayname.NewAuthBFFLookup(cfg.AuthBFFURL, cfg.InternalAuthSecret, nil),
		)

		// Settings S2 — Custom Domains: domainSvc + domainsHandler hoisted
		// above mode blocks so the storefront can also use the resolve endpoint.

		// Settings S3 — Subscription/Billing.
		// billingStripeClient is declared at func scope (see above) so the P11
		// lifecycle crons can reference it outside this admin-mode block.
		subscriptionRepo := subscription.NewRepository()
		var stripeAdapter subscription.StripeClient
		if cfg.StripeBillingSecretKey != "" {
			billingStripeClient = billingstripe.New(cfg.StripeBillingSecretKey)
			stripeAdapter = &stripeClientAdapter{c: billingStripeClient}

			// #660 — the tenant-wide platform discount. Constructed HERE,
			// before the plan-change orchestrator and the trial subscriber
			// below, because both take it as their T6 creation hook; the
			// platform-admin routes far below reuse this same instance.
			//
			// A construction failure is logged and leaves the service nil,
			// which is a supported state everywhere it is used: the two
			// creation paths skip the hook and the two operator routes stay
			// unmounted. It cannot fail on the audit writer here — the
			// emitter is unconditional — so in practice this only fires if a
			// future dependency is added and not wired.
			if svc, tdErr := tenantdiscount.NewService(tenantdiscount.Config{
				DB:     conn,
				Stripe: &tenantdiscount.StripeAdapter{C: billingStripeClient},
				Audit:  auditEmitter,
				Logger: log,
			}); tdErr != nil {
				log.Warn("tenant discount service not available", "err", tdErr)
			} else {
				tenantDiscountSvc = svc
			}
		} else {
			log.Warn("STRIPE_BILLING_SECRET_KEY not set — subscription checkout/portal will fail")
		}
		// #304 / #392 — the plan-catalog parallel run.
		//
		// Reads the console's published catalog and compares it against the one
		// compiled into internal/billing/pricing, logging differences. It
		// DECIDES NOTHING: prices still come from the compiled catalog. The
		// cutover is a separate change, gated on this reporting durably zero.
		//
		// Runs on its own ticker rather than on any request path, so a slow or
		// unreachable console cannot touch a customer payment — BACKLOG §P's
		// invariant. Unconfigured, nothing is started at all.
		if cfg.RunWorkers {
			startCatalogParityRun(cfg, log)
		}

		// tesserix-home#328 phase B — exercise the Cache's READ PATH.
		//
		// Sits beside the parity run because both belong on the pod that
		// reads the plan catalog, and does a deliberately different job: the
		// monitor above fetches directly to evidence reachability and data
		// agreement, this one resolves through the cache to exercise what
		// phase C will serve from (platformadmin/money.go, planchange,
		// reconciliation — all admin-side). It logs and discards; prices
		// still come from the compiled catalog. It carries its own
		// m.RunsAdmin() gate rather than relying on this block, so the mode
		// contract is stated and tested in one place.
		// See catalog_admin_resolve.go.
		startAdminCatalogResolve(m, cfg, log)

		// #726 step 2 — ingest the console's promo-code definitions.
		//
		// Unlike the plan catalog above, this one WRITES: a redemption's
		// promo_code_id is a foreign key into promo_codes, so the
		// definitions have to exist as rows. Boot plus a ticker, entirely on
		// its own goroutine — unconfigured or unreachable, the service
		// starts identically and promo_codes is left alone. It carries its
		// own m.RunsAdmin() gate for the same reason the resolve above does.
		// See promo_ingest.go.
		if cfg.RunWorkers {
			startPromoCatalogIngest(m, cfg, conn, log)
		}

		subscriptionSvc := subscription.NewService(subscription.ServiceConfig{
			DB:     conn,
			Repo:   subscriptionRepo,
			Stripe: stripeAdapter,
			Logger: log,
		})
		subscriptionHandler := admin.NewSubscriptionHandler(subscriptionSvc, log).WithStripe(billingStripeClient)
		if billingStripeClient != nil {
			subscriptionHandler.WithKeepStorePrices(admin.StripeKeepStorePrices{C: billingStripeClient})
		}

		// P4 Subscription plan change (upgrade/downgrade) — requires Stripe + stores repo.
		var changePlanHandler *admin.ChangePlanHandler
		if billingStripeClient != nil {
			planchangeStripe := &planchange.StripeClientAdapter{C: billingStripeClient}
			planChangeOrch := planchange.NewOrchestrator(planchange.Deps{
				DB:               conn,
				Stripe:           planchangeStripe,
				Emitter:          auditEmitter,
				SubscriptionRepo: subscriptionRepo,
				StoreRepo:        storesRepo,
			})
			changePlanHandler = admin.NewChangePlanHandler(planChangeOrch, log).
				WithCustomerEnsurer(subscriptionSvc)

			downgradeCron = planchange.NewDowngradeRecheckCron(planchange.CronDeps{
				DB:               conn,
				SubscriptionRepo: subscriptionRepo,
				StoreRepo:        storesRepo,
				Stripe:           planchangeStripe,
				Emitter:          auditEmitter,
				Logger:           log,
				// Interval defaults to 1h inside NewDowngradeRecheckCron.
				// Notifier: nil for now — email template lands in a later phase.
			})
		} else {
			log.Warn("STRIPE_BILLING_SECRET_KEY not set — /subscription/change-plan + downgrade cron disabled")
		}

		// Settings S4 — Audit Logs read endpoint (admin-only). The
		// emitter + repo are initialised unconditionally above so the
		// storefront pod can also write events.
		auditLogsHandler := admin.NewAuditLogsHandler(conn, auditRepo, log)

		// Wire the emitter into the handlers that own audited resources.
		// brandingHandler is wired below where it's constructed.
		ordersHandler.WithAudit(auditEmitter)
		productHandler.WithAudit(auditEmitter)
		domainsHandler.WithAudit(auditEmitter)
		customersHandler.WithAudit(auditEmitter)
		reviewsHandler.WithAudit(auditEmitter)
		couponHandler.WithAudit(auditEmitter)
		giftCardHandler.WithAudit(auditEmitter)
		loyaltyHandler.WithAudit(auditEmitter)
		subscriptionHandler.WithAudit(auditEmitter)
		paymentSettingsHandler.WithAudit(auditEmitter).WithSetupNotifications(notificationSvc)
		shippingSettingsHandler.WithSetupNotifications(notificationSvc)

		// Dashboard D1 wiring.
		dashboardHandler := admin.NewDashboardHandler(conn, log)

		// Setup-progress realtime wiring (snapshot + SSE + WS) — shares
		// the dashboard's checklist computation.
		setupProgressHandler := admin.NewSetupProgressHandler(conn, log)

		// Tickets D2 wiring — uses the shared ticketSvc hoisted above so
		// the storefront /support/tickets endpoint and the admin dashboard
		// read/write the same rows through the same service instance.
		ticketsHandler := admin.NewTicketsHandler(ticketSvc, log)
		ticketsHandler.WithAudit(auditEmitter)

		// Settings S5 — Notifications handler uses the shared notificationSvc
		// constructed above. Wire the notifier into lifecycle handlers so
		// events like new orders / cancellations / deliveries / returns fire
		// in-app notifications (respecting merchant preferences).
		notificationsHandler := admin.NewNotificationsHandler(notificationSvc, log)
		ordersHandler.WithNotifier(notificationSvc)
		returnsHandler.WithNotifier(notificationSvc)
		variantHandler.WithNotifier(conn, notificationSvc)
		shipmentsHandler.WithNotifier(notificationSvc)

		// B1 — Storefront Branding.
		brandingRepo := branding.NewRepository()
		brandingSvc := branding.NewService(branding.ServiceConfig{
			DB:     conn,
			Repo:   brandingRepo,
			Logger: log,
		})
		brandingHandler := admin.NewBrandingHandler(brandingSvc, log)
		brandingHandler.SetUploader(uploader)
		brandingHandler.WithAudit(auditEmitter)

		// Test-only branding seeder. Wired only when
		// MARKETPLACE_API_ENABLE_TEST_ROUTES=true so it can never leak
		// into a deployed environment. Used by the storefront visual-
		// regression Playwright suite to flip layout + homepage_content
		// between snapshots. brandingSeeder is declared at func scope.
		if os.Getenv("MARKETPLACE_API_ENABLE_TEST_ROUTES") == "true" {
			brandingSeeder = testroutes.NewBrandingSeeder(storesRepo, brandingSvc, log)
			log.Warn("test routes enabled — do not use in production")
		}

		// Pages (CMS).
		pageSvc := page.NewService(page.NewRepository(conn))
		pagesHandler := admin.NewPagesHandler(pageSvc, log)

		// B2 — Plan gate resolver (shared between admin and storefront).
		planResolver := plangate.NewPlanResolver(conn, subscriptionRepo)
		// Field-level plan gate for paid-tier branding fields (custom_css
		// requires Studio+). The branding handler was constructed above
		// before the resolver existed — wire it now via setter so the
		// gate is active before any request handler runs.
		brandingHandler.SetPlanResolver(planResolver)
		brandingHandler.SetCustomCSSGrant(os.Getenv("MARK8LY_CUSTOM_CSS_GRANT"))
		// Per-plan images-per-product cap (plangate.ImagesAllowed) on the
		// product-media Create handler. Also constructed before the
		// resolver, so wired via setter; see apps/onboarding plan doc
		// 2026-04-20-plangate-enforcement-gaps.md §P1.1.
		mediaHandler.SetPlanGate(planResolver, subscriptionRepo, conn)
		// Per-plan personalisation-fields cap (#962), same setter reason.
		personalisationHandler.SetPlanGate(planResolver, subscriptionRepo, conn)

		// P5 — Trial billing subscribe handler (deferred-charge card-add §5.3).
		var trialBillingHandler *admin.TrialBillingHandler
		var keepStoreHandler *admin.KeepStoreHandler
		if billingStripeClient != nil {
			trialSubscriber := trial.NewSubscriber(conn, &trial.StripeAdapter{C: billingStripeClient}, nil)
			if tenantDiscountSvc != nil {
				trialSubscriber = trialSubscriber.WithTenantDiscount(tenantDiscountSvc)
			}
			// The customer ensurer is what lets a merchant whose row was
			// created at signup (#827) actually add a card: that row
			// deliberately carries no Stripe customer, and trial.Subscribe
			// refuses without one.
			trialBillingHandler = admin.NewTrialBillingHandler(trialSubscriber, log).
				WithCustomerEnsurer(subscriptionSvc)
			keepStoreHandler = admin.NewKeepStoreHandler(
				keepstore.New(subscriptionSvc, &keepstore.StripeAdapter{C: billingStripeClient}),
				func(ctx context.Context, tenantID, storeID uuid.UUID) string {
					return subscription.AdminOrigin(ctx, conn, cfg.AdminBaseURLTemplate, tenantID, storeID)
				}, log)
		}

		// P10 — Promo-code engine (§7).
		promoRepo := promo.NewRepository()
		promoSvc := promo.NewService(conn, promoRepo, billingStripeClient, log).
			// A console-defined code may grant trial days as well as, or
			// instead of, a discount (#620). Without this the extension is
			// silently skipped and the merchant is told the code applied —
			// so ApplyPromo refuses rather than degrades when it is absent.
			//
			// A TRUE nil interface when Stripe is unconfigured, for the
			// reason trialStripe below documents at length: a typed nil
			// makes `e.Stripe != nil` true and panics on first use.
			WithTrialExtender(trial.NewExtender(promoTrialStripe(billingStripeClient)))
		promoHandler := admin.NewPromoHandler(conn, promoSvc, subscriptionRepo, log).WithAudit(auditEmitter)

		// P10 — 14-day cooling-off refund (§8).
		refundRepo := refund.NewRepository()
		refundSvc := refund.NewService(conn, refundRepo, subscriptionRepo, billingStripeClient, log)
		refundHandler := admin.NewRefundHandler(conn, refundSvc, log).WithAudit(auditEmitter)

		// P11 — Cancel handler (merchant-initiated cancellation + save-offer §15).
		//
		// The Stripe canceller is what makes a cancellation actually stop
		// the billing. Attached only when Stripe is configured; a store
		// whose row carries a stripe_subscription_id and finds none wired
		// is refused rather than cancelled locally (cancel.requireStripe).
		cancelSvc := cancel.NewService(conn, subscriptionRepo, auditEmitter, log).WithPromo(promoSvc).WithMailer(billingEmailClient)
		if billingStripeClient != nil {
			cancelSvc = cancelSvc.WithStripe(&cancel.StripeAdapter{C: billingStripeClient})
		}
		cancelHandler := cancel.NewHandler(cancelSvc, log)

		// P5 — Migration fast-path submit handler.
		migrationRepo = migration.NewRepository(conn)

		// #259 — the erasure inbox action. A construction failure is a wiring
		// bug and is fatal: degrading to a 501 here would present a broken
		// deployment as a deliberate "not implemented", which is exactly the
		// misreading this action was added to remove.
		// The uploader doubles as the object deleter when it is the real
		// GCS one; the fake implements Deleter too, so dev wiring is
		// identical and a test can assert on it.
		blobDeleter, _ := uploader.(media.Deleter)
		// And the private artwork bucket (#980). Without this a subject's
		// own erasure request left their photograph in the bucket and the
		// receipt said "skipped" — honest, and not good enough.
		var artworkDeleter media.Deleter
		if privateArtworkUploader != nil {
			artworkDeleter, _ = privateArtworkUploader.(media.Deleter)
		}
		customerEraser, err = newCustomerEraser(
			conn, log, blobDeleter, mediaBucket, artworkDeleter, privateMediaBucket)
		if err != nil {
			log.Error("marketplace-api: customer erasure executor could not be built", "err", err)
			os.Exit(1)
		}
		// #706: the fast path's 90-day domain-age gate is NOT enforced. No WHOIS
		// or RDAP lookup exists, so UnenforcedDomainAge accepts every domain and
		// eligibility rests entirely on the CSM review at
		// POST /internal/csm/migration-fast-path/:id/review. Logged rather than
		// left implicit so an operator reading boot logs learns the gate is inert
		// instead of inferring it from a passing check.
		log.Warn("migration fast-path: domain-age check NOT enforced — every domain is accepted; eligibility rests on CSM review (#706)")

		// The recipient lookup is a closure over conn rather than a handle
		// passed into the handler — see migration.RecipientLookup. Both
		// halves are total: a missing subscription row yields "", which
		// ValidateRecipient classifies as no_address, and a missing store
		// projection yields "your store".
		migrationRecipient := func(ctx context.Context, storeID uuid.UUID) (string, string) {
			return subscription.BillingEmailFor(ctx, conn, storeID),
				subscription.StoreNameFor(ctx, conn, storeID)
		}
		migrationHandler = migration.NewHandler(migrationRepo, migration.UnenforcedDomainAge{}, log).
			WithAudit(auditEmitter).
			WithEmail(billingEmailClient, migrationRecipient,
				migrationSentCounter{metrics.BillingEmailsSentTotal},
				migrationSkipCounter{metrics.BillingEmailsSkippedTotal})

		// P7 — tax-ID validation pipeline (§19). Registry holds 13 country
		// validators; NZ is flag-gated until counsel sign-off (§20.3). The
		// orchestrator wraps the registry with SEA queue insert + clock-pause
		// + advisory-lock CAS write of tax_id_validated.
		taxRegistry := taxreg.BuildDefault(taxreg.Config{
			HTTPClient:    &http.Client{Timeout: 15 * time.Second},
			NZEnabled:     cfg.NZTaxValidationEnabled,
			GSTNAuthToken: cfg.GSTNAuthToken,
			ABNGUID:       cfg.ABNGUID,
		})
		taxService = tax.NewService(tax.ServiceConfig{
			DB:       conn,
			Registry: taxRegistry,
			Audit:    auditEmitter,
			SEAQueue: seaqueue.New(conn),
			Clock:    tax.NewClockPauseTracker(conn),
		})
		taxHandler := admin.NewTaxHandler(conn, taxService, []byte(cfg.TaxAttestationIPHashKey))

		// P14 — enterprise API keys (§18.4). Repo + cache + service for the
		// admin endpoints; auth middleware + rate limiter + last-used worker
		// for the public R/W API mount (registered later when the public API
		// router lands — until then the auth surface is dormant but tested).
		apiKeysRepo := apikeys.NewRepo(conn)
		apiKeysCache := apikeys.NewCache(60 * time.Second)
		apiKeysService := apikeys.NewService(conn, apiKeysRepo, apiKeysCache, apikeys.EnvLive, auditEmitter)
		apiKeysHandler := admin.NewAPIKeysHandler(apiKeysService, planResolver, log)
		apiKeysIPHasher := ipprivacy.New([]byte(cfg.APIKeyIPHashKey))
		apiKeysLastUsed := apikeys.NewLastUsedWorker(apiKeysRepo, apiKeysIPHasher, log, 1024)
		_ = apiKeysCache    // referenced by middleware once the public API router mounts
		_ = apiKeysLastUsed // see above

		// On AWS, app credentials and break-glass logins live in SSM.
		var appSecrets carriersecrets.SecretClient
		if cfg.AppSecretsSSMPrefix != "" {
			appSecrets, err = newSSMSecrets(context.Background(), cfg.AppSecretsSSMPrefix)
			if err != nil {
				log.Error("init ssm client for app secrets", "err", err)
				os.Exit(1)
			}
		}
		var wlAppCredsSM appcredspkg.SM
		if appSecrets != nil {
			wlAppCredsSM = appcredspkg.NewClientSM(appSecrets, cfg.AppCredsProjectID)
		} else {
			appCredsBao, err := bao.New(bao.Config{
				Address:        cfg.OpenBaoAddr,
				Mount:          cfg.OpenBaoKVMount,
				KubernetesRole: cfg.OpenBaoRole,
			})
			if err != nil {
				log.Error("init openbao client for app credentials", "err", err)
				os.Exit(1)
			}
			wlAppCredsSM = appcredspkg.NewBaoSM(appCredsBao, cfg.AppCredsProjectID)
		}
		wlAppCredsSvc = appcredspkg.NewService(appcredspkg.Config{
			ProjectID: cfg.AppCredsProjectID,
			SM:        wlAppCredsSM,
			Emitter:   auditEmitter,
		})
		appCredentialsHandler := admin.NewAppCredentialsHandler(conn, subscriptionRepo, wlAppCredsSvc)
		appAddOnHandler := appaddon.NewHandler(appaddon.Config{
			DB:      conn,
			Stripe:  &appaddon.StripeClientAdapter{Client: billingStripeClient},
			SubRepo: subscriptionRepo,
		})

		// Tenant gate (#287) — refuses ALL admin traffic for a suspended
		// tenant, across every admin group (StoreMiddleware only covers
		// /admin/stores/:storeId). Degrades to a nil Gate — a no-op
		// middleware — when MARKETPLACE_PLATFORM_API_URL is unset,
		// matching how the other platform-api-backed features degrade.
		if cfg.PlatformAPIURL != "" {
			tenantGate = tenantgate.New(
				tenantdirectory.NewClient(cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil),
				log, 5*time.Minute)
			log.Info("admin: tenant suspension gate enabled", "url", cfg.PlatformAPIURL)
		} else {
			log.Info("admin: tenant suspension gate disabled (MARKETPLACE_PLATFORM_API_URL is empty)")
		}

		// TenantGate is assigned nil, not a method value on a nil *Gate,
		// when the gate itself is unwired: a method value formed on a nil
		// receiver is a non-nil func (RequireActiveTenant does its own
		// g == nil check internally), which would make every `!= nil`
		// guard downstream (admin/routes.go, admin/mobile_routes.go) dead
		// code — this is the third instance of that pattern on this
		// branch (#287 review, F3). Keeping the explicit nil here makes
		// those guards real instead of decorative.
		var adminTenantGateHandler gin.HandlerFunc
		if tenantGate != nil {
			adminTenantGateHandler = tenantGate.RequireActiveTenant()
		}

		// P13 §12.4 — break-glass emergency login (#642). Zero break-glass
		// accounts exist anywhere in this estate until cmd/break-glass-provision
		// is run per tenant, but the LOGIN ROUTE itself has never been
		// constructed here at all — NewBreakGlassLoginHandler was called
		// only in tests, so the route in admin/routes.go stayed permanently
		// unmounted (deps.BreakGlassLoginHandler == nil) regardless.
		//
		// OpenBao client construction mirrors cmd/break-glass-provision's
		// exactly (bao.New -> carriersecrets.NewBaoClient ->
		// breakglass.NewBaoSecretClient) rather than reaching into
		// carrierSecretStore above, which exposes no accessor to the
		// *bao.Client it may hold internally. bao.New does not authenticate
		// at construction — that happens lazily on first use — so this is
		// safe to build unconditionally even when ShippingSecretStore is
		// "inline" and nothing else in this process talks to OpenBao.
		breakGlassIPHMACKey := breakglass.HMACKey(cfg.BreakGlassIPHMACKey)
		breakGlassBaoClient, err := bao.New(bao.Config{
			Address:        cfg.OpenBaoAddr,
			Mount:          cfg.OpenBaoKVMount,
			KubernetesRole: cfg.OpenBaoRole,
		})
		if err != nil {
			log.Error("break-glass: openbao client init failed — /admin/break-glass/login stays unmounted", "err", err)
		} else {
			breakGlassRepo := breakglass.NewRepository(conn)
			var breakGlassStore carriersecrets.SecretClient = carriersecrets.NewBaoClient(breakGlassBaoClient)
			if appSecrets != nil {
				breakGlassStore = appSecrets
			}
			breakGlassSecrets := breakglass.NewSecretManager(breakglass.NewBaoSecretClient(breakGlassStore))
			breakGlassAudit := breakglass.NewAuditEmitter(auditEmitter, breakGlassIPHMACKey)
			var breakGlassSlack *breakglass.SlackClient
			if cfg.BreakGlassSlackWebhookURL != "" {
				breakGlassSlack = breakglass.NewSlackClient(cfg.BreakGlassSlackWebhookURL, breakglass.SlackChannel)
			}
			// SHARED with platformadmin.Deps.BreakGlassRateLimiter below —
			// exactly ONE *breakglass.LoginRateLimiter for both the login
			// path (records failures, resets on success) and the
			// clear-lockout write path (resets the same in-memory bucket
			// alongside the durable DB lock). Two separate instances here
			// would mean clear-lockout resets a map nobody reads: the
			// durable lockout row clears, the operator sees success, and
			// the in-memory limiter keeps refusing the IP (#642).
			breakGlassRateLimiter = breakglass.NewLoginRateLimiter()
			// The DURABLE window, backed by break_glass_login_attempts. It is
			// what makes the 3-strike threshold a property of the estate
			// rather than of whichever pod took the request, and therefore
			// what allows this deployment to run more than one replica —
			// which is what removes the total platform-admin outage on every
			// deploy (#846).
			breakGlassDBWindow := breakglass.NewDBLoginWindow(breakGlassRepo)
			breakGlassWindowReset = breakglass.NewCompositeWindow(
				breakGlassRateLimiter, breakGlassDBWindow)
			breakGlassLoginHandler = admin.NewBreakGlassLoginHandler(admin.BreakGlassDeps{
				Repo:        breakGlassRepo,
				Secrets:     breakGlassSecrets,
				Audit:       breakGlassAudit,
				Slack:       breakGlassSlack,
				RateLimiter: breakGlassRateLimiter,
				Window:      breakGlassDBWindow,
				IPHMACKey:   breakGlassIPHMACKey,
				Sessions:    authbffclient.NewSessionIssuer(cfg.AuthBFFURL, cfg.InternalAuthSecret, nil),
				Logger:      log,
			})

			// #404's write endpoints: rotate / disable / enable /
			// clear-lockout. Both must be non-nil or platformadmin leaves
			// all four unmounted while List (#333) keeps working.
			//
			// Held back until now on purpose: #404 argued that controls
			// over a feature nobody could reach "look delivered and cannot
			// work". That was right while the login route was unmounted
			// (#642) and while per-tenant SSO did not exist. Both shipped —
			// the route mounts, and #836 wired SSO onto a real identity
			// source — so break-glass now guards a failure mode that can
			// occur, and its controls should exist alongside it.
			//
			// The Rotator reuses the SAME repo, secret manager, audit
			// emitter and Slack client the login handler was built with, so
			// a rotation and a login cannot disagree about where the
			// credential lives.
			breakGlassRotator = breakglass.NewRotator(
				breakGlassRepo, breakGlassSecrets, breakGlassAudit, breakGlassSlack)
			breakGlassWriter = breakGlassRepo
		}

		// P13 §12 — per-tenant SSO (#820). Both surfaces are constructed
		// here or neither is: a merchant able to SAVE an IdP config that
		// nobody can then sign in with is the "looks delivered, does
		// nothing" state #820 was opened about.
		ssoRepo := sso.NewRepository(conn)
		ssoConfigHandler, ssoLogin := buildSSO(ssoDeps{
			cfg:      cfg,
			repo:     ssoRepo,
			stores:   storesRepo,
			platform: platformClient,
			bao:      breakGlassBaoClient,
			audit:    auditEmitter,
			log:      log,
		})
		ssoLoginHandler = ssoLogin

		adminDeps = admin.Deps{
			BreakGlassLoginHandler:      breakGlassLoginHandler,
			SSOConfigHandler:            ssoConfigHandler,
			TenantGate:                  adminTenantGateHandler,
			Maintenance:                 maint,
			ProductHandler:              productHandler,
			CategoryHandler:             categoryHandler,
			VariantHandler:              variantHandler,
			MediaHandler:                mediaHandler,
			PersonalisationHandler:      personalisationHandler,
			OrdersHandler:               ordersHandler,
			InStoreHandler:              inStoreHandler,
			ReturnsHandler:              returnsHandler,
			AbandonedCartsHandler:       abandonedCartsHandler,
			StoresHandler:               storesHandler,
			BulkHandler:                 bulkHandler,
			CSVImportsHandler:           csvImportsHandler,
			AssistedOnboarding:          assistedHandler,
			PaymentSettingsHandler:      paymentSettingsHandler,
			ShippingSettingsHandler:     shippingSettingsHandler,
			DeliverySettingsHandler:     admin.NewDeliverySettingsHandler(delivery.NewService(conn).WithManualDelivery(cfg.ManualDelivery), log),
			WarehousesHandler:           admin.NewWarehousesHandler(conn, log).WithAudit(auditEmitter),
			ShipmentsHandler:            shipmentsHandler,
			OrderPersonalisationHandler: orderPersonalisationHandler,
			TaxSettingsHandler:          taxSettingsHandler,
			SettingsMetaHandler:         settingsMetaHandler,
			CouponHandler:               couponHandler,
			GiftCardHandler:             giftCardHandler,
			LoyaltyHandler:              loyaltyHandler,
			CampaignHandler:             campaignHandler,
			SegmentHandler:              segmentHandler,
			CustomersHandler:            customersHandler,
			ReviewsHandler:              reviewsHandler,
			AccountHandler:              accountHandler,
			DomainsHandler:              domainsHandler,
			SubscriptionHandler:         subscriptionHandler,
			PromoHandler:                promoHandler,
			RefundHandler:               refundHandler,
			ChangePlanHandler:           changePlanHandler,
			CancelHandler:               cancelHandler,
			TrialBillingHandler:         trialBillingHandler,
			KeepStoreHandler:            keepStoreHandler,
			BillingWritesEnabled:        cfg.BillingWritesEnabled,
			MigrationFastPathHandler:    migrationHandler,
			TaxHandler:                  taxHandler,
			APIKeysHandler:              apiKeysHandler,
			APIKeysLogger:               log,
			AppCredentialsHandler:       appCredentialsHandler,
			AppAddOnHandler:             appAddOnHandler,
			AuditLogsHandler:            auditLogsHandler,
			NotificationsHandler:        notificationsHandler,
			DashboardHandler:            dashboardHandler,
			SetupProgressHandler:        setupProgressHandler,
			TicketsHandler:              ticketsHandler,
			BrandingHandler:             brandingHandler,
			PagesHandler:                pagesHandler,
			WebhooksHandler:             webhooksHandler,
			PlanResolver:                planResolver,
			StoresMiddleware:            storeMW,
			SubscriptionStatusLoader:    readonly.LoadStatus(readonly.StatusLoaderConfig{DB: conn, Repo: subscriptionRepo, Logger: log}),
			SubscriptionReadOnlyGate:    readonly.RequireActive(readonly.Config{}),
			AuthzMiddleware:             authzMW,
			InternalSecret:              cfg.InternalAuthSecret,
			AuditIngestSecret:           cfg.AuditIngestSecret,
		}
	}

	// Mobile storefront support chat (#118) is UNWIRED. Its customer auth
	// was a GIP ID-token verifier (storefront.GIPCustomerVerifier), deleted
	// with the rest of the GIP surface in #787. No Zitadel replacement was
	// built on purpose: the only client of
	// /api/v1/mobile/storefront/stores/:storeSlug/support was the
	// single-tenant storefront mobile app, which never shipped and was
	// itself deleted in #792 — there is nothing to test a new verifier
	// against. #792 rebuilds these routes, and their auth, when a
	// storefront app exists again.

	// Mobile admin deps — Bearer auth for external mobile clients.
	var mobileDeps admin.MobileDeps
	var pubsubPushHandler gin.HandlerFunc
	if m == mode.Admin || m == mode.Both {
		// Bearer verifier for mobile admin routes. Zitadel is the only
		// issuer since #786 — the GIP/Firebase verifier is gone, so a
		// misconfigured or unreachable Zitadel disables mobile admin
		// routes rather than quietly running them on a legacy path.
		// cfg.ZitadelEnabled=true here always carries a non-empty issuer
		// + audience: config.Load's Config.ValidateZitadel is checked
		// unconditionally, so a missing value already panicked main() at
		// boot, before this code could ever run misconfigured.
		tokenVerifier := selectMobileTokenVerifier(context.Background(), cfg, log,
			func(ctx context.Context, issuer, audience string) (auth.TokenVerifier, error) {
				return auth.NewZitadelVerifier(ctx, issuer, audience)
			},
		)
		pushRepo := push.NewRepository(conn)
		pushTokenHandler := admin.NewPushTokenHandler(pushRepo, log)
		pushSender := push.NewSender(&http.Client{Timeout: 10 * time.Second})
		// Public, OIDC-authenticated Pub/Sub push delivery. Mounted at
		// /pubsub/merchant-push (see route registration). Safe to expose:
		// it verifies the caller is our push subscription before any work.
		pubsubPushHandler = push.NewPubsubPushHandler(push.PubsubPushConfig{
			Sender:         pushSender,
			Repo:           pushRepo,
			Logger:         log,
			Audience:       cfg.PushOIDCAudience,
			ServiceAccount: cfg.PushOIDCServiceAccount,
		})

		// Team management + account deletion both proxy platform-api's
		// internal endpoints, so they share one teamproxy client — reusing
		// the SAME platform client config as the storefront store lookups
		// (already wired in prod), so no new chart env is needed. Nil when
		// the platform URL is unset — both handlers, and their routes,
		// then stay unmounted.
		var teamHandler *admin.TeamHandler
		var mobileAccountHandler *admin.MobileAccountHandler
		var myTenantsHandler *admin.MobileMyTenantsHandler
		var mobileLoginHandler *admin.MobileLoginHandler
		var mobileIDPHandler *admin.MobileIDPHandler
		// Under Cognito the platform API runs in this process (served under
		// /platform), so the same client backs team, account deletion and
		// tenant discovery for the app. Only the auth-bff sign-in below is
		// Zitadel-era; Cognito sign-in is wired with the auth routes.
		if cfg.PlatformAPIURL != "" {
			teamClient := teamproxy.NewClient(cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
			teamHandler = admin.NewTeamHandler(teamClient, log)
			mobileAccountHandler = admin.NewMobileAccountHandler(teamClient, log)
			// Mobile tenant discovery (#686). Shares the platform client
			// above — no new chart env. Unset platform URL leaves it nil
			// and the route unmounted, which is the pre-existing shape for
			// every platform-backed mobile route.
			myTenantsHandler = admin.NewMobileMyTenantsHandler(teamClient, log)
			// Public mobile sign-in (#686). Needs auth-bff as well as the
			// platform client; both env vars already exist on this
			// deployment, so no chart change. Unset AUTH_BFF_URL leaves it
			// nil and the route unmounted.
			if cfg.AuthBFFURL != "" && cfg.IdentityProvider != "cognito" {
				authBFF := authbffclient.NewMobileLoginClient(cfg.AuthBFFURL, cfg.InternalAuthSecret, nil)
				mobileLoginHandler = admin.NewMobileLoginHandler(teamClient, authBFF, log)
				// "Continue with Google" (#686 item 1). Shares the same
				// auth-bff client and the same tenant lookup as password
				// login; the only extra input is the bridge-page return
				// URL, which is built from config here and never from
				// anything the device sends.
				mobileIDPHandler = admin.NewMobileIDPHandler(teamClient, authBFF, cfg.MobileIDPReturnURL, log)
			} else {
				log.Info("mobile login: AUTH_BFF_URL empty; mobile sign-in route disabled")
			}
		} else {
			log.Info("team: platform client not configured (MARKETPLACE_PLATFORM_API_URL empty); team + account-deletion routes disabled")
		}

		mobileDeps = admin.MobileDeps{
			Deps:                 adminDeps,
			TokenVerifier:        tokenVerifier,
			SignInUnavailable:    cfg.IdentityProvider == "cognito",
			PushTokenHandler:     pushTokenHandler,
			TeamHandler:          teamHandler,
			MobileAccountHandler: mobileAccountHandler,
			MyTenantsHandler:     myTenantsHandler,
			LoginHandler:         mobileLoginHandler,
			IDPHandler:           mobileIDPHandler,
			// Resolves X-Acting-Tenant-Id via the same FGA client the rest
			// of the admin surface already checks permissions against.
			// Since #786 this is the ONLY source of tenancy on the mobile
			// admin group: Zitadel tokens carry no tenant_id claim, and
			// auth.BearerAuth ignores one if a token ever did.
			TenantMembershipChecker: fgaClient,
			TenantMembershipLogger:  log,
		}
	}

	// Storefront wiring — constructed for storefront and both modes. The
	// admin process never mounts the storefront group so these
	// dependencies would go unused there.
	var storefrontDeps storefront.Deps
	if m == mode.Storefront || m == mode.Both {
		productRepoSF := product.NewRepository(conn)
		categoryRepoSF := category.NewRepository(conn)
		storesRepoSF := stores.NewRepository(conn)
		var storefrontPlatformClient stores.Client
		if cfg.PlatformAPIURL != "" {
			storefrontPlatformClient = stores.NewHTTPClient(cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
		} else {
			storefrontPlatformClient = stubPlatformClient{}
		}
		slugFlight := &singleflight.Group{}
		slugCache := stores.NewSlugCache(storesRepoSF, storefrontPlatformClient, slugFlight, 5*time.Minute)
		storefrontHandler := storefront.NewStorefrontHandler(productRepoSF, categoryRepoSF, storesRepoSF, log).
			// Public base for the merchant mockup behind the 2D composite
			// (#966). Same value product_media.url is already built with.
			WithMediaBaseURL(cfg.MediaPublicBaseURL).
			WithWatermarks(conn)

		// Orders M5 — public checkout endpoint. Storefront mode does not
		// run the outbox publisher (admin mode owns that), but it DOES
		// produce outbox_events rows that the admin replica drains.
		orderRepoSF := order.NewRepository()
		outboxRepoSF := outbox.NewRepository(conn)
		orderSvcSF := order.NewService(conn, orderRepoSF, outboxRepoSF)
		// Return service — also wired in storefront mode so the customer
		// self-service "request a return/replace" endpoint can enqueue
		// return_requested events (admin replica drains them into the
		// notification hub).
		returnRepoSF := order.NewReturnRepository()
		returnSvcSF := order.NewReturnService(conn, returnRepoSF, orderRepoSF, orderSvcSF, outboxRepoSF)
		checkoutHandler := storefront.NewCheckoutHandler(conn, orderSvcSF, orderRepoSF, log).
			WithAudit(auditEmitter).
			WithNotifier(notificationSvc).
			// #230 — without this a storefront sale does not touch
			// inventory and oversells without limit.
			WithStockHolds(stockhold.NewRepository())

		countryRepo := country.NewRepository(conn)
		countryHandler := country.NewHandler(countryRepo)

		// Coupon storefront wiring (Marketing M1) — shares couponSvc instance.
		couponValidateHandler := storefront.NewCouponValidateHandler(couponSvc, log)

		// Gift cards — Marketing M2.
		giftCardRepoSF := giftcard.NewRepository()
		// Storefront purchase flow: same shared email transport as
		// admin-issued cards, the store's own branding for the email,
		// and the store's configured Stripe gateway (payment_gateway_configs).
		giftCardMailerSF := giftcard.NewDeliveryMailer(emailSender, cfg.EmailFrom, log).WithLoader(templateLoader)
		giftCardBrandingSvcSF := branding.NewService(branding.ServiceConfig{
			DB:     conn,
			Repo:   branding.NewRepository(),
			Logger: log,
		})
		giftCardThemeLoaderSF := giftcard.NewStoreThemeLoader(conn, giftCardBrandingSvcSF, cfg.StorefrontBaseURLTemplate)
		giftCardGatewayResolver := giftcard.NewDBGatewayResolver(conn).WithSecretStore(carrierSecretStore).WithEncryptor(apiKeyEncryptor).WithStripePlatformKey(cfg.StripeConnectSecretKey)
		giftCardSvcSF := giftcard.NewServiceWithMailer(conn, giftCardRepoSF, giftCardMailerSF, giftCardThemeLoaderSF, log).
			WithGatewayResolver(giftCardGatewayResolver)
		giftCardSFHandler := storefront.NewGiftCardStorefrontHandler(giftCardSvcSF, log)

		// Loyalty M3 storefront wiring.
		loyaltyRepoSF := loyalty.NewRepository()
		loyaltySvcSF := loyalty.NewService(conn, loyaltyRepoSF, log)
		sfLoyaltyHandler := storefront.NewLoyaltyHandler(loyaltySvcSF, log)

		// C1 — Customer profiles and account.
		customerRepo := customer.NewRepository(conn)
		customerSvc := customer.NewService(conn, customerRepo, log).WithAudit(auditEmitter)
		customerAccountHandler := storefront.NewCustomerAccountHandler(conn, customerRepo, customerSvc, log)
		customerNotificationsHandler := storefront.NewCustomerNotificationsHandler(notificationSvc)

		// C3 — Reviews.
		reviewRepoSF := review.NewRepository(conn)
		reviewSvcSF := review.NewService(conn, reviewRepoSF, log)
		sfReviewsHandler := storefront.NewReviewsHandler(reviewSvcSF, reviewRepoSF, productRepoSF, log).
			WithNotifier(notificationSvc)

		// C4 — Wishlists.
		wishlistRepo := wishlist.NewRepository(conn)
		wishlistHandler := storefront.NewWishlistHandler(wishlistRepo, log).WithWatermarks(conn)

		// B1 — Storefront Branding (public endpoint).
		brandingRepoSF := branding.NewRepository()
		brandingSvcSF := branding.NewService(branding.ServiceConfig{
			DB:     conn,
			Repo:   brandingRepoSF,
			Logger: log,
		})
		campaignRepoSF := campaign.NewRepository(conn)
		sfBrandingHandler := storefront.NewBrandingHandler(brandingSvcSF, conn, campaignRepoSF, couponRepo, log)

		// Pages (CMS) — storefront public read.
		pageSvcSF := page.NewService(page.NewRepository(conn))
		sfPagesHandler := storefront.NewPagesHandler(pageSvcSF, log)

		// P5b — extended checkout, payment methods, shipping rates, webhooks.
		checkoutExtHandler := storefront.NewCheckoutExtHandler(conn, orderSvcSF, couponSvc, giftCardSvcSF, apiKeyEncryptor, log).
			WithStripePlatformKey(cfg.StripeConnectSecretKey).
			WithManagedShipping(managedShipping).
			// #230 — this is the handler routes.go actually mounts when
			// wired, so enforcement here is what stops the oversell.
			WithStockHolds(stockhold.NewRepository()).
			WithAudit(auditEmitter).
			WithSecretStore(carrierSecretStore).
			WithNotifier(notificationSvc).
			WithDelivery(delivery.NewService(conn).WithManualDelivery(cfg.ManualDelivery))
		checkoutExtHandler.SetLoyaltyService(loyaltySvcSF)
		paymentMethodsHandler := storefront.NewPaymentMethodsHandler(conn, apiKeyEncryptor, log).
			WithSecretStore(carrierSecretStore)
		shippingRatesHandler := storefront.NewShippingRatesHandler(conn, apiKeyEncryptor, log).
			WithManagedShipping(managedShipping).
			WithSecretStore(carrierSecretStore).
			WithDelivery(delivery.NewService(conn).WithManualDelivery(cfg.ManualDelivery))
		shippingOptionsHandler := storefront.NewShippingOptionsHandler(conn, log).
			WithManagedShipping(managedShipping).
			WithDelivery(delivery.NewService(conn).WithManualDelivery(cfg.ManualDelivery))
		webhookHandler := storefront.NewWebhookHandler(conn, orderSvcSF, log).
			WithStripeConnectWebhookSecret(cfg.StripeConnectWebhookSecret).
			WithSquareConnect(cfg.SquareWebhookSignatureKey, cfg.SquareWebhookURL()).
			WithEncryptor(apiKeyEncryptor).
			WithSecretStore(carrierSecretStore).
			WithGiftCardService(giftCardSvcSF).
			WithLoyaltyService(loyaltySvcSF).
			WithNotifier(notificationSvc).
			// Enables /webhooks/:storeSlug/:provider — spec §2.3 scoped
			// route. Without this the legacy /webhooks/:provider is the
			// only mount, and it fails closed on ambiguous multi-tenant
			// configs. Share the same slug cache as the storefront group.
			WithStoreCache(slugCache)
		// Order document mailer for the storefront — needed so the
		// customer self-service cancel path can fire the cancellation
		// email itself (the admin OrdersHandler.dispatchCancellationEmail
		// only runs when the admin route was hit).
		orderDocMailerSF := orderdoc.NewDocumentMailer(emailSender, cfg.EmailFrom, log).WithLoader(templateLoader)
		if pf := orderdoc.NewHTTPStorefrontPDFFetcher(cfg.StorefrontBaseURLTemplate, cfg.InternalAuthSecret); pf != nil {
			orderDocMailerSF = orderDocMailerSF.WithStorefrontPDFFetcher(pf)
		}
		orderDocBrandingSvcSF := branding.NewService(branding.ServiceConfig{
			DB:     conn,
			Repo:   branding.NewRepository(),
			Logger: log,
		})
		orderDocSvcSF := orderdoc.NewService(conn, orderDocMailerSF, orderRepoSF, orderDocBrandingSvcSF, cfg.StorefrontBaseURLTemplate).
			WithLogger(log)
		// Wire the docMailer onto the webhook handler so a successful
		// payment-captured event auto-fires the buyer's invoice email
		// (the "order placed, here's your invoice" message). Same
		// orderdoc.Service the customer self-cancel path uses; the
		// mailer is fire-and-forget on a detached context so a
		// SendGrid blip never re-queues the webhook.
		webhookHandler.WithDocMailer(orderDocSvcSF)
		// F175: an order the gift card or points cover in full skips the
		// provider and is confirmed through the same path as a paid one.
		checkoutExtHandler.WithPaidOrderConfirmer(webhookHandler.ConfirmPaid)

		// Refund coordinator for the storefront's own self-cancel auto-refund
		// (spec §4). Built independently from the admin block's
		// refundCoordinator — that one is scoped inside the mode.Admin
		// block and out of reach here in a mode.Storefront-only process.
		refundGatewayEnabledSF := os.Getenv("REFUND_GATEWAY_ENABLED") == "true"
		paymentSvcSF := payment.NewService(payment.NewRepository(conn))
		refundResolverSF := orderrefund.NewResolver(conn).WithSecretStore(carrierSecretStore).WithEncryptor(apiKeyEncryptor).WithStripePlatformKey(cfg.StripeConnectSecretKey)
		refundCoordinatorSF := orderrefund.NewCoordinator(conn, refundResolverSF, paymentSvcSF, orderSvcSF, orderRepoSF, refundGatewayEnabledSF).WithLogger(log)
		log.Info("refund coordinator wired (storefront)", "gateway_enabled", refundGatewayEnabledSF)

		// The buyer's own artwork on their order page (#966). Signs reads
		// against the PRIVATE bucket, and only ever for a signed-in
		// customer who owns the order — see the handler.
		//
		// The type assertion is not defensive noise: the fake uploader
		// used by `make dev` cannot sign, and handing the handler a
		// signer-less uploader would make it log a warning per line
		// instead of simply omitting the link.
		var buyerArtworkSigner media.SignedReadURLGenerator
		if privateArtworkUploader != nil {
			if sg, ok := privateArtworkUploader.(media.SignedReadURLGenerator); ok {
				buyerArtworkSigner = sg
			}
		}

		orderDetailHandler := storefront.NewOrderDetailHandler(conn, orderRepoSF, orderSvcSF, orderDocSvcSF, log).
			WithReturns(returnSvcSF, returnRepoSF).
			WithNotifier(notificationSvc).
			WithArtwork(buyerArtworkSigner).
			WithEasyshipStatus(carrierSecretStore, cfg.ManualDelivery).
			WithRefunds(refundCoordinatorSF)

		// Support tickets — public contact form endpoint. Shares the
		// ticketSvc with admin so created rows surface on the admin
		// dashboard immediately.
		sfTicketsHandler := storefront.NewTicketsHandler(ticketSvc, log).
			WithNotifier(notificationSvc).
			WithAudit(auditEmitter)

		// P11 — Customer portal (GDPR order-history + erasure §15.4).
		customerPortalHandler := customerportal.NewHandler(conn, log)

		// Buyer artwork (#963). Nil unless a PRIVATE bucket is configured,
		// and nil means the routes are never registered. See the
		// privateArtworkUploader block above for why there is no fallback
		// to the public media bucket.
		var personalisationUploadsHandler *storefront.PersonalisationUploadsHandler
		if privateArtworkUploader != nil {
			uploadSvc := personalisationupload.NewService(personalisationupload.Config{
				DB:       conn,
				Repo:     personalisationupload.NewRepository(conn),
				Products: product.NewRepository(conn),
				Uploader: privateArtworkUploader,
				Bucket:   privateMediaBucket,
				Logger:   log,
			})
			personalisationUploadsHandler = storefront.NewPersonalisationUploadsHandler(uploadSvc, log)
			log.Info("personalisation uploads: enabled", "bucket", privateMediaBucket)
		} else {
			log.Info("personalisation uploads: disabled (MARKETPLACE_PRIVATE_GCS_BUCKET is empty)")
		}

		storefrontDeps = storefront.Deps{
			Handler:                storefrontHandler,
			Maintenance:            maint,
			CheckoutHandler:        checkoutHandler,
			CheckoutExtHandler:     checkoutExtHandler,
			PaymentMethodsHandler:  paymentMethodsHandler,
			ShippingRatesHandler:   shippingRatesHandler,
			ShippingOptionsHandler: shippingOptionsHandler,
			WebhookHandler:         webhookHandler,
			OrderDetailHandler:     orderDetailHandler,
			CouponValidateHandler:  couponValidateHandler,
			GiftCardHandler:        giftCardSFHandler,
			LoyaltyHandler:         sfLoyaltyHandler,
			SlugCache:              slugCache,
			OrdersGate:             gate.NewLoader(gate.RepoReader{DB: conn, Repo: subscription.NewRepository()}, 30*time.Second, nil),
			StorefrontKey:          cfg.StorefrontKey,
			CountryHandler:         countryHandler,
			// C1 customer auth.
			CustomerAccountHandler:       customerAccountHandler,
			CustomerNotificationsHandler: customerNotificationsHandler,
			CustomerService:              customerSvc,
			CustomerSessionSecret:        cfg.CustomerSessionSecret,
			// C3 reviews.
			ReviewsHandler: sfReviewsHandler,
			// C4 wishlists.
			WishlistHandler: wishlistHandler,
			// #232 — server-side stock holds. Placed at cart-add for
			// HoldTTL, committed inside the order transaction at checkout.
			CartHoldsHandler:              storefront.NewCartHoldsHandler(conn, stockhold.NewRepository(), log),
			UnsubscribeHandler:            storefront.NewUnsubscribeHandler(conn, campaign.NewUnsubscribeSigner(cfg.EncryptionKey), log),
			PersonalisationUploadsHandler: personalisationUploadsHandler,
			// B1 branding.
			BrandingHandler:       sfBrandingHandler,
			PagesHandler:          sfPagesHandler,
			DomainResolveHandler:  domainsHandler.ResolveDomain,
			TicketsHandler:        sfTicketsHandler,
			CustomerPortalHandler: customerPortalHandler,
			NotifyMeHandler:       storefront.NewNotifyMeHandler(notifyme.NewRepository(conn), productRepoSF, log),
			ReceiptsHandler: storefront.NewReceiptsHandler(
				instore.NewReceiptService(conn, orderDocSvcSF, cfg.StorefrontBaseURLTemplate), log).WithWatermarks(conn),
			Logger: log,
		}
	}

	// CSV import worker — runs in admin and both modes. On startup, recover
	// orphaned jobs (stale heartbeat > 15 min → paused). Then poll for
	// queued jobs and run them.
	//
	// Until #897 this loop counted the backlog and logged it, and nothing
	// dispatched: every upload sat at queued forever while the UI reported
	// the job as accepted. The dispatcher below is what the count was
	// always describing.
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	if cfg.RunWorkers {
		startMaintenancePoller(workerCtx, cfg, conn, log)
	}

	// The former platform-api, served under /platform in every mode: the storefront reads
	// store lookups from it too. Its outbox drainer is a worker like the others.
	var platformHandler http.Handler
	var platformSend notify.SendFunc
	if cfg.PlatformEnabled {
		h, startPlatformWorkers, send, perr := platformserver.Setup(maint)
		if perr != nil {
			log.Error("platform: setup", "err", perr)
			os.Exit(1)
		}
		platformHandler = h
		platformSend = send
		if cfg.RunWorkers {
			startPlatformWorkers(workerCtx)
		}
		log.Info("platform: serving under /platform", slog.Bool("run_workers", cfg.RunWorkers))
	}
	var workerDone <-chan struct{}
	if (m == mode.Admin || m == mode.Both) && cfg.RunWorkers {
		csvRepo := csvjob.NewRepository(conn)

		// Recovery scan on startup.
		if err := csvjob.RecoverOrphanedJobs(context.Background(), csvRepo, csvjob.OrphanWindow, log); err != nil {
			log.Error("csvjob: recovery scan failed", "err", err)
			// Non-fatal — proceed without recovery.
		} else {
			log.Info("csvjob: recovery scan complete")
		}

		if csvStore == nil || csvProductSvc == nil {
			// No bucket: Submit already refuses, so there is nothing for a
			// dispatcher to drain. Say so once rather than spinning.
			log.Warn("csvjob: dispatcher not started (object storage unavailable)")
		} else {
			d := csvjob.NewDispatcher(csvjob.DispatcherConfig{
				Repo:       csvRepo,
				Stores:     csvjob.NewStoreLookup(conn),
				Products:   csvProductSvc,
				Reader:     csvStore,
				ErrFactory: csvStore,
				Logger:     log,
			})
			workerDone = d.Start(workerCtx, 5*time.Second)
			log.Info("csvjob: dispatcher started")
		}
	}

	// Assisted-onboarding file retention: archive, then delete. In-process, so it costs nothing extra.
	if assistedSvc != nil && cfg.RunWorkers && (m == mode.Admin || m == mode.Both) {
		go assistedSvc.RunNoticeWorker(workerCtx)
		retention := 6 * time.Hour
		if cfg.AISetupEnabled {
			retention = 15 * time.Minute // frees AI runs cut off by a restart within StuckAfter + 15 minutes
		}
		_ = assistedSvc.StartRetentionWorker(workerCtx, retention)
		log.Info("assisted onboarding: retention and auto-approve worker started (6h interval)")
	}

	if cfg.RunWorkers && (m == mode.Admin || m == mode.Both) {
		go ticketSvc.RunFeatureNoticeWorker(workerCtx)
	}

	// Loyalty point expiry worker — runs daily, admin/both modes only.
	var expiryWorkerDone <-chan struct{}
	if (m == mode.Admin || m == mode.Both) && cfg.RunWorkers {
		loyaltyRepoWorker := loyalty.NewRepository()
		expiryWorker := loyalty.NewExpiryWorker(conn, loyaltyRepoWorker, log)
		expiryWorkerDone = expiryWorker.Start(workerCtx, 24*time.Hour)
		log.Info("loyalty: expiry worker started (24h interval)")
	}

	// Campaign send worker — runs in admin and both modes.
	// On startup, recover stuck campaigns (stale heartbeat > 15 min → paused).
	// Then poll for sendable campaigns every 5s.
	var campaignWorkerDone <-chan struct{}
	if (m == mode.Admin || m == mode.Both) && cfg.RunWorkers {
		campaignRepo := campaign.NewRepository(conn)

		// Recovery scan on startup.
		if err := campaign.RecoverStuckCampaigns(context.Background(), campaignRepo, conn, campaign.StaleDuration, log); err != nil {
			log.Error("campaign: recovery scan failed", "err", err)
			// Non-fatal — proceed without recovery.
		} else {
			log.Info("campaign: recovery scan complete")
		}

		// Polling goroutine.
		campaignDone := make(chan struct{})
		campaignWorkerDone = campaignDone
		// Campaign dispatch rides the shared transport (SES in AWS)
		// with Resend fallback, log-only locally (decided
		// once by email.NewFromConfig) so the worker still runs either way.
		// In AWS campaigns send from their own domain and configuration set,
		// SES only (Resend has no identity for that domain).
		var dispatcher campaign.Dispatcher = campaign.NewEmailDispatcher(emailSender, cfg.EmailFrom, log).
			WithCampaignDomain(cfg.CampaignEmailFrom, cfg.CampaignSESConfigurationSet)
		log.Info("campaign: email dispatcher enabled")
		// Load per-store branding into the campaign envelope so customer
		// emails match the merchant's storefront theme, not the platform's.
		brandingSvcForCampaign := branding.NewService(branding.ServiceConfig{
			DB:     conn,
			Repo:   branding.NewRepository(),
			Logger: log,
		})
		themeLoader := campaign.NewStoreThemeLoader(conn, brandingSvcForCampaign)

		// Per-tenant per-store monthly cap enforcement (spec §10). Re-instantiated
		// here because campaignBudgetSvc lives in a separate scope earlier in
		// main; the service is stateless (just wraps the *gorm.DB) so creating
		// another handle is free. Without this, merchants could send unlimited
		// campaign emails regardless of plan.
		campaignBudgetSvcForWorker := campaignbudget.NewService(conn)
		sendWorker := campaign.NewSendWorker(campaign.SendWorkerConfig{
			DB:          conn,
			Repo:        campaignRepo,
			Dispatcher:  dispatcher,
			ThemeLoader: themeLoader,
			Budget:      campaignBudgetSvcForWorker,
			Notifier:    notificationSvc,
			// Keyed off ENCRYPTION_KEY (required in prod) with its own label.
			Unsubscribe:               campaign.NewUnsubscribeSigner(cfg.EncryptionKey),
			StorefrontBaseURLTemplate: cfg.StorefrontBaseURLTemplate,
			Logger:                    log,
		})
		go func() {
			defer close(campaignDone)
			sendWorker.Run(workerCtx)
		}()
		log.Info("campaign: send worker started")
	}

	// SES bounces and complaints (SES → SNS → SQS) update email_sends through
	// the same Applier as the Resend webhook.
	if (m == mode.Admin || m == mode.Both) && cfg.RunWorkers && cfg.MailEventsQueueURL != "" && conn != nil {
		awsCfg, err := awsconfig.LoadDefaultConfig(context.Background())
		if err != nil {
			log.Error("emailevents: aws config; SES events consumer not started", "err", err)
		} else {
			w := emailevents.NewQueueWorker(sqs.NewFromConfig(awsCfg), cfg.MailEventsQueueURL,
				emailevents.NewApplier(conn, log).Apply, log)
			go w.Run(workerCtx)
			log.Info("emailevents: SES events consumer started")
		}
	}

	// Outbox publisher — runs in admin and both modes because admin owns
	// draining, not because the storefront produces nothing. It does: public
	// checkout in storefront mode writes outbox_events rows through
	// orderSvcSF (see the Orders M5 wiring above), and this replica drains
	// them. Running a second publisher there would duplicate the poll, not
	// find an empty table.
	publisherCtx, publisherCancel := context.WithCancel(context.Background())
	defer publisherCancel()
	var publisherDone <-chan struct{}
	if (m == mode.Admin || m == mode.Both) && cfg.RunWorkers {
		pub := outbox.New(outbox.Config{
			Repo:      outbox.NewRepository(conn),
			DB:        conn,
			Logger:    log,
			Interval:  2 * time.Second,
			BatchSize: 100,
		})
		publisherDone = pub.Start(publisherCtx)
		log.Info("outbox publisher started")
	}

	// Outbound webhooks (#562). Two loops beside the outbox publisher, on the
	// same engines: a merchant subscription is admin-domain state, and the
	// storefront replica must not run a second copy of either poll.
	//
	// In-process rather than a separate Deployment, deliberately. The
	// alternative costs another chart, another ArgoCD Application and another
	// pod's memory on a cluster that has already had rollouts deadlock under
	// memory pressure. FOR UPDATE SKIP LOCKED makes both loops safe across
	// KEDA replicas. The bounded worker batch and the 5s per-request timeout
	// in internal/webhook cap what a slow merchant endpoint can tie up.
	//
	// Because dispatch and delivery are decoupled by webhook_deliveries,
	// moving the delivery loop to its own workload later is a deployment
	// change, not a redesign.
	webhookCtx, webhookCancel := context.WithCancel(context.Background())
	defer webhookCancel()
	var webhookDispatcherDone, webhookWorkerDone <-chan struct{}
	if (m == mode.Admin || m == mode.Both) && cfg.RunWorkers {
		whSubs := webhook.NewSubscriptionRepo(conn)
		whDeliveries := webhook.NewDeliveryRepo(conn)
		whSender := webhook.NewSender(ssrfguard.New(nil), nil)

		dispatcher := webhook.NewDispatcher(conn, whSubs, whDeliveries, log, 100)
		webhookDispatcherDone = dispatcher.Start(webhookCtx, 5*time.Second)

		// notify is nil: merchant notification on auto-disable is NOT wired
		// yet. Design decision 3 describes emailing the merchant, and that
		// email is still outstanding — see the design doc, which records
		// what actually ships. What a merchant gets today is the disabled
		// subscription surfaced in admin settings with its
		// disabled_reason/disabled_at, plus a server-side warning log; a
		// merchant who is not looking at admin learns nothing until they do.
		// Known gap, deliberately not papered over here.
		worker := webhook.NewWorker(whDeliveries, whSubs, whSender, log, 4, nil)
		webhookWorkerDone = worker.Start(webhookCtx, 5*time.Second)

		log.Info("webhook dispatcher and delivery worker started")

		// Merchant push outbox (AWS). Under GKE, Pub/Sub delivers instead
		// and nothing is ever queued, so the worker idles harmlessly.
		if cfg.GCPProjectID == "" || cfg.PushEventsTopic == "" {
			pushWorker := push.NewOutboxWorker(conn, push.NewRepository(conn),
				push.NewSender(&http.Client{Timeout: 10 * time.Second}), log)
			pushWorker.Start(webhookCtx, 5*time.Second)
			log.Info("merchant push outbox worker started")
		}
	}

	// Public country endpoint — available in ALL modes (admin, storefront, both).
	// When storefront mode is active, it's already wired via storefrontDeps.
	// For admin-only mode, we register it directly on the admin engine below.
	var countryPublicHandler *country.Handler
	if m == mode.Admin {
		countryRepo := country.NewRepository(conn)
		countryPublicHandler = country.NewHandler(countryRepo)
	}

	// Vendor — Phase 1 of the tenant/vendor/store refactor. See
	// docs/superpowers/specs/2026-04-14-tenant-vendor-store-architecture-design.md
	// Handler only mounted in admin/both modes; storefront has no reason to
	// expose the /internal vendor endpoints.
	var vendorHandler *vendor.Handler
	if m == mode.Admin || m == mode.Both {
		vendorHandler = vendor.NewHandler(vendorSvc)
	}

	// Stripe billing webhook handler + orphan cron — mounted outside the admin
	// auth middleware so Stripe can POST without X-Internal-Auth. Only active
	// when STRIPE_BILLING_WEBHOOK_SECRET is set.
	var stripeBillingWebhookHandler gin.HandlerFunc
	if cfg.StripeBillingWebhookSecret != "" {
		allowed := make(map[string]bool, len(cfg.StripeAllowedEventTypes))
		for _, t := range cfg.StripeAllowedEventTypes {
			allowed[t] = true
		}
		dispatcher := dispatch.New(auditEmitter)

		// Email adapter — the real template client (render → SendGrid → Resend),
		// shared with the dunning, trial reminder and win-back crons so failover
		// and attribution are identical wherever billing mail originates.
		// WithDB hands the dispatcher a NON-transactional handle: the
		// trial-billed confirmation claims a billing_email_sends row before
		// sending, and that claim has to survive a rollback of the webhook
		// transaction it is sent from (see dispatch.sendTrialBilled).
		dispatcherEmailClient := billingEmailClient
		dispatcher.WithEmail(dispatcherEmailClient).
			WithDB(conn).
			WithSkipCounter(dispatchSkipCounter{metrics.BillingEmailsSkippedTotal}).
			WithSentCounter(dispatchSentCounter{metrics.BillingEmailsSentTotal}).
			WithAdminURLTemplate(cfg.AdminBaseURLTemplate)

		// P7 §19.2: annotate B2B invoices with the reverse-charge clause on
		// invoice.finalized for validated tax IDs in reverse-charge jurisdictions.
		dispatcher.WithReverseChargeAnnotator(billingStripeClient)

		// #704: radar.early_fraud_warning carries a charge id and no customer,
		// so attributing a Radar fraud warning to a store needs a live Stripe
		// charge lookup. A nil client (no billing key) leaves the getter unset
		// and every warning is recorded as unattributed rather than dropped.
		dispatcher.WithChargeGetter(billingStripeClient)

		// A keep-store checkout's card becomes the customer's invoice default.
		// A nil client leaves it unset; the row still records card-on-file.
		dispatcher.WithCustomerDefaulter(billingStripeClient)

		// Lets a checkout replace a stored subscription id whose Stripe
		// subscription has ended. Nil client: a stored id is never replaced.
		dispatcher.WithSubscriptionGetter(billingStripeClient)

		webhookH := webhooks.NewStripeHandler(webhooks.StripeHandlerConfig{
			DB:     conn,
			Secret: cfg.StripeBillingWebhookSecret,
			Repo:   webhookevents.NewRepository(),
			Dispatch: func(ctx context.Context, tx *gorm.DB, e webhookevents.StripeWebhookEvent) error {
				return dispatcher.Dispatch(ctx, tx, e)
			},
			AllowedTypes: allowed,
			MaxBodyBytes: cfg.WebhookMaxBodyBytes,
			// Same cap as the orphan cron below: an event must not be
			// flagged by one recovery path while the other still treats it
			// as live.
			MaxRetries: cfg.OrphanRetryMaxCount,
			Logger:     log,
		})
		stripeBillingWebhookHandler = webhookH.Handle

		// Orphan cron — retries unprocessed webhook events on a fixed interval.
		orphanCron := dispatch.NewCron(dispatch.CronConfig{
			DB:             conn,
			Repo:           webhookevents.NewRepository(),
			Dispatcher:     dispatcher,
			PagerDuty:      &dispatch.HTTPPagerDuty{URL: cfg.PagerDutyWebhookURL},
			StaleThreshold: cfg.OrphanStaleThreshold,
			Interval:       cfg.OrphanRetryInterval,
			MaxRetries:     cfg.OrphanRetryMaxCount,
		})
		if !cfg.RunWorkers {
			log.Info("stripe billing: orphan cron not started (RUN_WORKERS=false)")
		} else if err := orphanCron.Start(workerCtx); err != nil {
			log.Error("orphan cron failed to start", "err", err)
		} else {
			defer orphanCron.Stop()
			log.Info("stripe billing: orphan cron started", "interval", cfg.OrphanRetryInterval)
		}
	} else {
		log.Warn("STRIPE_BILLING_WEBHOOK_SECRET not set — /webhooks/stripe-billing not mounted")
	}

	if downgradeCron != nil && cfg.RunWorkers {
		if err := downgradeCron.Start(workerCtx); err != nil {
			log.Error("downgrade-recheck cron failed to start", "err", err)
		} else {
			defer downgradeCron.Stop()
			log.Info("planchange: downgrade-recheck cron started")
		}
	}

	// P5 trial + anomaly crons — daily lifecycle work routed through the shared
	// scheduler pattern the orphan cron established.
	trialScheduler := cron.New()

	// GKE runs these as CronJobs; on AWS the single workers task runs them
	// (IN_PROCESS_SWEEPS=true there only, so GKE never double-runs them).
	if os.Getenv("IN_PROCESS_SWEEPS") == "true" {
		addSweep := func(spec, name string, run func(context.Context) error) {
			if _, err := trialScheduler.AddFunc(spec, func() {
				ctx, cancel := context.WithTimeout(workerCtx, 110*time.Second)
				defer cancel()
				if err := run(ctx); err != nil {
					log.Error(name+" failed", "err", err)
				}
			}); err != nil {
				log.Error("register "+name, "err", err)
			}
		}
		var domainSetupMu sync.Mutex
		addSweep("@every 1m", "custom domain setup", func(ctx context.Context) error {
			if !domainSetupMu.TryLock() {
				return nil
			}
			defer domainSetupMu.Unlock()
			return domainSvc.ReconcilePending(ctx, 100)
		})
		if trackingSync != nil {
			addSweep("@every 2m", "tracking sync", func(ctx context.Context) error {
				sum := trackingSync(ctx)
				log.Info("tracking sync done", "examined", sum.Examined, "updated", sum.Updated, "errors", sum.Errors)
				return nil
			})
		}
		if refundSweep != nil {
			addSweep("@every 5m", "refund sweep", func(ctx context.Context) error {
				n, err := refundSweep(ctx)
				if err == nil && n > 0 {
					log.Info("refund sweep done", "resumed", n)
				}
				return err
			})
		}
		// Online orders left unpaid (buyer abandoned the payment page) give
		// their stock back; see order.UnpaidCancelAfter for the window.
		unpaidOrders := order.NewService(conn, order.NewRepository(), outbox.NewRepository(conn))
		addSweep("*/15 * * * *", "unpaid order sweep", func(ctx context.Context) error {
			n, err := unpaidOrders.CancelUnpaid(ctx, order.UnpaidCancelAfter, 200)
			if n > 0 {
				log.Info("unpaid order sweep done", "cancelled", n)
			}
			return err
		})
		if squareTokenSweep != nil {
			addSweep("29 * * * *", "square token renewal", func(ctx context.Context) error {
				n, err := squareTokenSweep(ctx)
				if err == nil && n > 0 {
					log.Info("square token renewal done", "renewed", n)
				}
				return err
			})
		}
		addSweep("17 * * * *", "stock-hold sweep", func(ctx context.Context) error {
			_, err := stockhold.NewRepository().Sweep(ctx, conn, 500)
			return err
		})
		// Buyer artwork no order claimed. Unlike the others this one is load-bearing
		// (photos of people), so a failure logs at Error every run.
		if privateArtworkUploader != nil {
			addSweep("43 * * * *", "personalisation upload sweep", func(ctx context.Context) error {
				repo := personalisationupload.NewRepository(conn)
				svc := personalisationupload.NewService(personalisationupload.Config{
					DB: conn, Repo: repo, Uploader: privateArtworkUploader, Bucket: privateMediaBucket, Logger: log,
				})
				_, err := personalisationupload.NewSweeper(repo, svc, log).Sweep(ctx)
				return err
			})
		}
	}

	// Back-in-stock emails (F59), every 5 minutes wherever workers run. Rows
	// are claimed before sending, so two workers never send the same one.
	backInStock := notifyme.NewSweeper(conn, emailSender, cfg.EmailFrom,
		giftcard.NewStoreThemeLoader(conn, branding.NewService(branding.ServiceConfig{
			DB: conn, Repo: branding.NewRepository(), Logger: log,
		}), cfg.StorefrontBaseURLTemplate), log)
	var backInStockMu sync.Mutex
	if _, err := trialScheduler.AddFunc("@every 5m", func() {
		if !backInStockMu.TryLock() {
			return
		}
		defer backInStockMu.Unlock()
		ctx, cancel := context.WithTimeout(workerCtx, 4*time.Minute)
		defer cancel()
		n, err := backInStock.Run(ctx)
		if err != nil {
			log.Error("back-in-stock sweep failed", "err", err)
		} else if n > 0 {
			log.Info("back-in-stock sweep done", "sent", n)
		}
	}); err != nil {
		log.Error("register back-in-stock sweep", "err", err)
	}

	// billingEmailClient, not dunningEmailClient: the latter is declared
	// further down, after this cron is built. Same underlying template
	// client either way.
	expiryCron := trial.NewExpiryCron(conn, auditEmitter, log, nil).
		WithEmail(billingEmailClient,
			trialSentCounter{metrics.BillingEmailsSentTotal},
			trialSkipCounter{metrics.BillingEmailsSkippedTotal}).
		WithAdminURLTemplate(cfg.AdminBaseURLTemplate)
	if _, err := trialScheduler.AddFunc(trial.ExpirySpec, func() {
		if err := expiryCron.Run(workerCtx); err != nil {
			log.Error("trial expiry cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register trial expiry cron", "err", err)
	}

	activationCron := trial.NewActivationCron(conn, metrics.TrialActivationDay30Total, log, nil)
	if _, err := trialScheduler.AddFunc(trial.ActivationSpec, func() {
		if err := activationCron.Run(workerCtx); err != nil {
			log.Error("trial activation cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register trial activation cron", "err", err)
	}

	anomalyCron := signup.NewAnomalyCron(conn, signup.NoOpSlack{}, metrics.TrialSignupAnomalyAlertsTotal, log, nil)
	if _, err := trialScheduler.AddFunc(signup.AnomalySpec, func() {
		if err := anomalyCron.Run(workerCtx); err != nil {
			log.Error("signup anomaly cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register signup anomaly cron", "err", err)
	}

	// Audit log retention — daily prune at 02:00 UTC. Per-plan windows
	// (Trial/Starter 90d, Studio 365d, Pro unlimited) are encoded in the
	// audit package's retentionBuckets. Multi-tenant safe: each DELETE
	// joins audit_logs to store_subscriptions on store_id, so a tenant's
	// rows are pruned only against their OWN plan. Additionally, the same
	// pass also prunes actor_type='operator' rows at seven years via a
	// join-less path, because those rows carry no store_id and are
	// unreachable by the plan-based DELETE (#365).
	auditPruneCron := audit.NewPruneCron(conn, log, nil, 0).
		WithCounter(func(label string, n int64) {
			metrics.AuditPruneRowsDeletedTotal.WithLabelValues(label).Add(float64(n))
		})
	if _, err := trialScheduler.AddFunc(audit.PruneSpec, func() {
		if _, err := auditPruneCron.Run(workerCtx); err != nil {
			log.Error("audit prune cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register audit prune cron", "err", err)
	}

	// webhook_events retention — daily prune at 03:30 UTC (#440). Two
	// windows, in the table's own vocabulary: status='processed' rows go at
	// 30 days, everything else (in practice 'received' — the unprocessed,
	// stuck case someone may still want to inspect or replay) at 90 days.
	// This table has no tenant_id, store_id or customer link, so neither
	// GDPR erasure nor tenant purge can reach the raw provider payloads it
	// stores; age is the only axis available. 03:30 is clear of every other
	// daily cron in the service.
	webhookPruneCron := webhookprune.NewPruneCron(conn, log, nil, 0).
		WithCounter(func(label string, n int64) {
			metrics.WebhookPruneRowsDeletedTotal.WithLabelValues(label).Add(float64(n))
		})
	if _, err := trialScheduler.AddFunc(webhookprune.PruneSpec, func() {
		if _, err := webhookPruneCron.Run(workerCtx); err != nil {
			log.Error("webhook prune cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register webhook prune cron", "err", err)
	}

	// Platform admin idempotency sweep — daily at 09:45 UTC, deletes
	// idempotency_keys rows past expiry. Unconditional: the workers task
	// that runs this cron is not where platform-admin auth is configured.
	if _, err := trialScheduler.AddFunc(platformadmin.SweepSpec, func() {
		deleted, err := platformadmin.SweepExpiredIdempotencyKeys(workerCtx, conn)
		if err != nil {
			log.Error("platform admin idempotency sweep failed", "err", err)
			return
		}
		log.Info("platform admin idempotency sweep complete", "rows_deleted", deleted)
	}); err != nil {
		log.Error("register platform admin idempotency sweep cron", "err", err)
	}

	// P17 T10 — daily Stripe reconciliation, in-process rather than the
	// CronJob its cmd/ tool was written for.
	//
	// The counter it emits (mark8ly_subscription_reconciliation_drift_total)
	// is registered on the in-process default registry, and the recording
	// rule subscription:reconciliation_drift:rate1h reads it. A short-lived
	// Job cannot deliver that: nothing scrapes a pod that exits in minutes,
	// and the estate has no Pushgateway. So the alert StripeReconciliationDrift
	// could never fire, whatever the Dockerfile and manifests said — verified
	// against live Prometheus, which holds zero series for that metric.
	//
	// This process is already scraped (prometheus.io/scrape on the pod), so
	// running the pass here puts the counter where the rule is looking.
	// RunWithLock, not RunOnce: two replicas serve this deployment and the
	// SKIP LOCKED in the fetch query does not serialise them.
	if billingStripeClient != nil {
		// Register the heartbeat here, not in the package's init(), so it
		// is published only by a pod that will really run the pass — a
		// gauge registered anywhere else sits at unix 0 and reads as "last
		// succeeded in 1970" forever.
		reconciliation.MustRegisterCronMetrics(prometheus.DefaultRegisterer)

		reconciler := reconciliation.New(conn, billingStripeClient, auditEmitter, log)
		if _, err := trialScheduler.AddFunc(reconciliation.Spec, func() {
			drift, err := reconciler.RunWithLock(workerCtx)
			if err != nil {
				log.Error("reconciliation cron failed", "err", err)
				return
			}
			log.Info("reconciliation cron complete", "drift_count", drift)
		}); err != nil {
			log.Error("register reconciliation cron", "err", err)
		}
	} else {
		log.Warn("reconciliation cron not registered — no Stripe client configured")
	}

	if cfg.RunWorkers {
		trialScheduler.Start()
	}
	defer trialScheduler.Stop()
	log.Info("P5 crons started", "count", 6)

	// P6 dunning + SCA recovery crons. Emails route through the real
	// template client as of #381 — recipients come from
	// store_subscriptions.email, and an unknown or placeholder address is
	// counted as skipped rather than reported as delivered.
	dunningEmailClient := billingEmailClient

	ladderCron := dunning.NewStepDailyLadder(conn, auditEmitter, log,
		dunning.WrapPrometheusCounter(metrics.DunningSuppressedRefundWindowTotal),
		nil)
	if _, err := trialScheduler.AddFunc(dunning.LadderSpec, func() {
		if err := ladderCron.Run(workerCtx); err != nil {
			log.Error("dunning ladder cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register dunning ladder cron", "err", err)
	}

	dunningEmailsCron := dunning.NewSendDunningEmails(conn, dunningEmailClient, log,
		dunning.WrapPrometheusCounterVec(metrics.DunningEmailsSentTotal),
		nil).WithSkipCounter(dunning.WrapPrometheusSkipCounter(metrics.BillingEmailsSkippedTotal))
	if _, err := trialScheduler.AddFunc(dunning.DunningEmailsSpec, func() {
		if err := dunningEmailsCron.Run(workerCtx); err != nil {
			log.Error("dunning emails cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register dunning emails cron", "err", err)
	}

	scaRemindersCron := dunning.NewSendPaymentActionReminders(conn, dunningEmailClient, log,
		dunning.WrapPrometheusCounterVec(metrics.PaymentActionRemindersSentTotal),
		nil).WithSkipCounter(dunning.WrapPrometheusSkipCounter(metrics.BillingEmailsSkippedTotal))

	// P7 §19.5 — quarterly tax-ID revalidation cron. Daily 02:00 UTC. Re-runs
	// the validator for each subscription with a >90d-old validation; on
	// definitive failure flips tax_id_validated=false, opens a 14d grace
	// window, and unpublishes the storefront on day 14. Subscription status
	// stays 'active' (billing continues — "no perverse incentive" §19.5).
	// Skipped when taxService is nil (storefront-only mode).
	if taxService != nil {
		revalidationCron := &revalidation.Cron{
			DB:    conn,
			Svc:   taxService,
			Audit: auditEmitter,
		}
		// Register (not a bare AddFunc) so the pass runs under revalidation's
		// own 30-minute timeout. Without it the cron inherits workerCtx, which
		// has no deadline — so a stalled pass would hang forever and every
		// later fire would queue behind it, leaking a goroutine and a
		// connection per day (#396).
		if _, err := revalidation.Register(trialScheduler, *revalidationCron); err != nil {
			log.Error("register tax revalidation cron", "err", err)
		}
	}

	if _, err := trialScheduler.AddFunc(dunning.PaymentActionRemindersSpec, func() {
		if err := scaRemindersCron.Run(workerCtx); err != nil {
			log.Error("SCA reminders cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register SCA reminders cron", "err", err)
	}

	// Trial-end reminders — escalating nudges for merchants without a payment
	// method (T-15 / T-10 / T-7 / T-3 / T-1) and a single heads-up for
	// merchants with a card on file (T-1 before auto-billing). Idempotency
	// via the trial_reminders table (migration 088). See spec §5.3.
	trialRemindersCron := dunning.NewSendTrialReminders(conn, dunningEmailClient, log,
		dunning.WrapPrometheusCounterVec(metrics.TrialRemindersSentTotal),
		nil).WithSkipCounter(dunning.WrapPrometheusSkipCounter(metrics.BillingEmailsSkippedTotal)).
		WithAdminURLTemplate(cfg.AdminBaseURLTemplate)
	if _, err := trialScheduler.AddFunc(dunning.TrialRemindersSpec, func() {
		if err := trialRemindersCron.Run(workerCtx); err != nil {
			log.Error("trial reminders cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register trial reminders cron", "err", err)
	}

	// Publish a zero for every label these crons can emit.
	//
	// A CounterVec with no children exports nothing, so until the first send
	// each of these counters is ABSENT from Prometheus — and absent is
	// indistinguishable from "the cron is dead". The trial ladder is the
	// sharp case: its first live window is a merchant's T-15, so the metric
	// would stay absent for weeks on a perfectly healthy deployment.
	dunning.PublishZeroSeries(
		metrics.TrialRemindersSentTotal,
		metrics.PaymentActionRemindersSentTotal,
		metrics.DunningEmailsSentTotal,
	)

	log.Info("P6 dunning crons registered", "count", 4)

	// P11 lifecycle crons — post-cancellation pipeline + win-back + GDPR portal.
	// All registered on the shared trialScheduler (same thread pool as P5/P6).
	p11SubscriptionRepo := subscription.NewRepository()
	p11HardDeleteRunner := harddelete.NewRunner(conn, billingStripeClient, auditEmitter, log).
		WithReaper(purgeReaper)

	// P15 delivery path (#702). The finalize cron used to emit
	// subscription.pro_app_cancelled and then log that it "would notify"
	// a service that was never built; this is that service, called
	// in-process through the small notifier interface the subscription
	// package defines.
	//
	// The consumer discovers the App Store app id HERE, at cancellation,
	// rather than lazily at day 30/60: the advancer purges every stored
	// credential at day 90, including the ASC key discovery asks with.
	//
	// proAppNotifier stays a TRUE nil interface when wlAppCredsSvc is nil
	// (MODE=storefront) — a typed nil would satisfy FinalizeCron's
	// `notifier != nil` check and then fail on first use, the #288 shape.
	var proAppNotifier lifecycle.ProAppTeardownNotifier
	if wlAppCredsSvc != nil {
		proAppNotifier = wllifecycle.NewProAppCancelledConsumer(conn, nil).
			WithLogger(log).
			WithDiscovery(&wllifecycle.Discovery{
				// A REAL App Store Connect client, built per tenant from
				// that tenant's stored credentials — a FakeClient here
				// would see zero apps and refuse every teardown. The
				// advancer below is wired the same way, so the day-30/60
				// writes reach Apple for real too.
				Apple:  wllifecycle.NewAppleListerFactory(wlAppCredsSvc),
				Creds:  wlAppCredsSvc,
				Logger: log,
			})
	} else {
		log.Info("P15 pro-app teardown notifier not wired (MODE=storefront, wlAppCredsSvc nil)")
	}

	finalizeCron := lifecycle.NewFinalizeCron(conn, auditEmitter, log, nil).
		WithProAppTeardownNotifier(proAppNotifier)
	if _, err := trialScheduler.AddFunc(lifecycle.FinalizeSpec, func() {
		if err := finalizeCron.Run(workerCtx); err != nil {
			log.Error("lifecycle finalize cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register lifecycle finalize cron", "err", err)
	}

	closeCron := lifecycle.NewCloseCron(conn, auditEmitter, log, nil)
	if _, err := trialScheduler.AddFunc(lifecycle.CloseSpec, func() {
		if err := closeCron.Run(workerCtx); err != nil {
			log.Error("lifecycle close cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register lifecycle close cron", "err", err)
	}

	queueHardDeleteCron := lifecycle.NewQueueHardDeleteCron(conn, auditEmitter, log, nil)
	if _, err := trialScheduler.AddFunc(lifecycle.QueueHardDeleteSpec, func() {
		if err := queueHardDeleteCron.Run(workerCtx); err != nil {
			log.Error("lifecycle queue-hard-delete cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register lifecycle queue-hard-delete cron", "err", err)
	}

	hardDeleteCron := lifecycle.NewHardDeleteCron(conn, p11SubscriptionRepo, p11HardDeleteRunner, auditEmitter, log, nil)
	if _, err := trialScheduler.AddFunc(lifecycle.HardDeleteSpec, func() {
		if err := hardDeleteCron.Run(workerCtx); err != nil {
			log.Error("lifecycle hard-delete cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register lifecycle hard-delete cron", "err", err)
	}

	winBackEmailClient := billingEmailClient

	// The win-back only ever VALIDATES a promo code — it never redeems one —
	// so this service is constructed with a nil Stripe client on purpose.
	// promo.Service.ValidateCode makes no Stripe call, and handing the cron a
	// client it must not use would be an invitation to start using it.
	//
	// It DOES get a trial extender, which is a different thing: ValidateCode
	// never calls Extend, but it does refuse a trial-extension code that has
	// no way to be delivered. Without one here, the win-back's validate
	// would disagree with the redeem path about a code that carries days.
	winBackPromo := promo.NewService(conn, promo.NewRepository(), nil, log).
		WithTrialExtender(trial.NewExtender(promoTrialStripe(billingStripeClient)))

	winBackCron := lifecycle.NewWinBackCron(conn, winBackEmailClient, log, nil).
		WithSkipCounter(lifecycleSkipCounter{metrics.BillingEmailsSkippedTotal}).
		WithSentCounter(lifecycleSentCounter{metrics.BillingEmailsSentTotal}).
		WithPromo(winBackPromo)
	if _, err := trialScheduler.AddFunc(lifecycle.WinBackSpec, func() {
		if err := winBackCron.Run(workerCtx); err != nil {
			log.Error("lifecycle win-back cron failed", "err", err)
		}
	}); err != nil {
		log.Error("register lifecycle win-back cron", "err", err)
	}

	log.Info("P11 lifecycle crons registered", "count", 5)

	// P10 — billing archive expiry sweeper (§23.2 7-year retention).
	archiveSweeper := billingarchive.NewSweeper(conn, log)
	if _, err := trialScheduler.AddFunc("@daily", func() {
		if _, err := archiveSweeper.RunOnce(workerCtx); err != nil {
			log.Error("billing archive sweeper failed", "err", err)
		}
	}); err != nil {
		log.Error("register billing archive sweeper cron", "err", err)
	}
	log.Info("P10 billing archive sweeper registered")

	// P9 — campaign budget crons: trial ramp (00:00 UTC daily) + monthly reset (00:05 UTC on 1st).
	// Both registered on the shared trialScheduler alongside P5/P6/P11 crons.
	if _, err := campaignbudgetcron.RegisterTrialRampJob(trialScheduler, conn); err != nil {
		log.Error("register campaign trial ramp cron", "err", err)
	}
	if _, err := campaignbudgetcron.RegisterMonthlyResetJob(trialScheduler, conn); err != nil {
		log.Error("register campaign monthly reset cron", "err", err)
	}
	log.Info("P9 campaign budget crons registered", "count", 2)

	// P17 — MRR USD rollup collector. Registered with the default Prometheus
	// registry so it is scraped automatically via the existing /metrics handler.
	// The FXRepository reads from the fx_rates table populated by the
	// cmd/fx-rate-refresh CronJob (migration 063).
	fxRepo := metrics.NewFXRepository(conn)
	mrrCollector := metrics.NewMRRRollup(conn, fxRepo, log)
	prometheus.MustRegister(mrrCollector)
	log.Info("P17 MRR rollup collector registered")

	// P17 Task 11 — billing_archive expiry gauge. Counts rows expiring soon
	// and rows already expired (awaiting sweeper) at each scrape.
	archiveExpiryCollector := metrics.NewBillingArchiveExpiryCollector(conn, log)
	prometheus.MustRegister(archiveExpiryCollector)
	log.Info("P17 billing_archive expiry collector registered")

	// ──────────────────────────────────────────────────────────────────
	// P15 — White-label mobile-app add-on: credential store + teardown
	// lifecycle cron (spec §13.5, §18.9).
	//
	// Credential store (appcreds): uses GCP Secret Manager in production
	// when APPCREDS_PROJECT_ID is set; falls back to an in-memory FakeSM
	// for dev so `make dev` boots without GCP auth. Every read/write/
	// delete emits an audit event + increments a Prometheus counter.
	//
	// Apple/Google/Firebase clients: all three are the REAL
	// implementations. Fakes here would have been worse than nothing —
	// apple.FakeClient's BlockDownloads/PullApp succeed without calling
	// Apple, and firebase.FakeClient.ArchiveProject returns a nil error
	// by default, so the advancer would write downloads_blocked, pulled
	// and firebase_archived into the append-only lifecycle table for a
	// teardown that touched nothing (#702 T3). Play's day-30 halt is
	// real; its day-60 unpublish has no Android Publisher API at all and
	// returns a refusal. Firebase remains a stub returning ErrNotWired.
	// Both are recorded as "NOT performed" beside the status and counted
	// by white_label_app_lifecycle_step_skipped_total — an honest "not
	// done" instead of a silent success.
	//
	// Apple and Google are wired as per-tenant FACTORIES: their
	// credentials are per-tenant and the advancer walks a multi-tenant
	// cohort, so there is no single client that can serve it.
	//
	// The lifecycle cron registers on the shared trialScheduler so it
	// shares the same thread pool and shutdown semantics as P5/P6/P11
	// crons. Production spec: "0 5 * * *" (05:00 UTC daily).
	// ──────────────────────────────────────────────────────────────────
	// wlAppCredsSvc is assigned above inside the admin-mode block. On
	// MODE=storefront it's nil and we skip the lifecycle cron — the
	// storefront pod has no business running the teardown advancer.
	if wlAppCredsSvc != nil {
		wlAdvancer := wllifecycle.NewAdvancer(wllifecycle.Config{
			DB:       conn,
			Apple:    wllifecycle.NewAppleTeardownFactory(wlAppCredsSvc),
			Google:   wllifecycle.NewGoogleTeardownFactory(wlAppCredsSvc),
			Firebase: wlfirebase.New(),
			Creds:    wlAppCredsSvc,
			Clock:    time.Now,
			Logger:   log,
		})
		if _, err := trialScheduler.AddFunc(cfg.WhiteLabelLifecycleCron, func() {
			if err := wlAdvancer.AdvanceDue(workerCtx); err != nil {
				log.Error("P15 white-label lifecycle advance failed", "err", err)
			}
		}); err != nil {
			log.Error("register P15 white-label lifecycle cron", "err", err)
		}
		log.Info("P15 white-label lifecycle cron registered",
			"spec", cfg.WhiteLabelLifecycleCron,
			"appcreds_mode", func() string {
				if cfg.AppCredsProjectID == "" {
					return "fake"
				}
				return "gcp"
			}())
	} else {
		log.Info("P15 white-label lifecycle cron skipped (MODE=storefront, wlAppCredsSvc nil)")
	}

	// trialStripe stays a TRUE nil interface when Stripe is not configured.
	// Assigning &trialStripeAdapter{c: nil} unconditionally would make
	// Extender.Stripe != nil TRUE and panic on the first card-backed
	// extension, after the row lock is taken — the same shape as #288's
	// typed-nil gipDeleter. The nil interface is a supported configuration:
	// card-backed trials get ErrStripeManaged, exactly as before #358.
	var trialStripe trial.StripeTrialUpdater
	if billingStripeClient != nil {
		trialStripe = &trialStripeAdapter{c: billingStripeClient}
	} else {
		log.Warn("STRIPE_BILLING_SECRET_KEY not set — card-backed trials cannot be extended (409 stripe_managed)")
	}

	// tenantDiscounter stays a TRUE nil interface unless the service was
	// really constructed, for the same reason trialStripe above does: a
	// typed nil assigned into platformadmin.Deps.TenantDiscount is a
	// non-nil interface value and would defeat Register's mount guard.
	//
	// The service itself is built up in the admin-mode block, beside the
	// Stripe client and the two subscription-creation paths that share it
	// (#660 T6). It is nil here when Stripe billing is unconfigured, when
	// MODE=storefront so that block never ran, or when construction failed —
	// and unlike trials there is no degraded mode to fall back to. Every
	// operation this service performs IS a Stripe operation
	// (tenantdiscount.ErrNoStripeClient), and it refuses construction
	// without an audit writer as well (ErrNoAuditWriter), so a missing
	// dependency leaves the two discount routes unmounted rather than
	// mounted and answering an error.
	var tenantDiscounter platformadmin.TenantDiscounter
	if tenantDiscountSvc != nil {
		tenantDiscounter = tenantDiscountSvc
	} else {
		log.Warn("tenant discount service not available — tenant discounts cannot be applied or removed (routes unmounted)")
	}

	// Seller sign-in (the auth-bff port). Admin engine only.
	var mountAuthRoutes func(*gin.Engine)
	if cfg.AuthRoutesEnabled && (m == mode.Admin || m == mode.Both) {
		var mobile *mobileKit
		mountAuthRoutes, mobile, err = setupAuthRoutes(cfg, conn, fgaClient, platformSend, auditEmitter, domainStoresRepo, log)
		if err != nil {
			log.Error("auth routes", "err", err)
			os.Exit(1)
		}
		log.Info("auth: seller sign-in routes mounted")
		// The merchant app on Cognito: mark8ly-issued bearer tokens replace
		// Zitadel's, and the public sign-in routes replace the 503s.
		if mobile != nil {
			mobileDeps.TokenVerifier = mobile.Verifier
			mobileDeps.CognitoAuth = mobile.Handler
			mobileDeps.SignInUnavailable = false
			log.Info("mobile admin: Cognito sign-in and bearer tokens enabled")
		}
	}
	// Shopper sign-in on the Cognito shoppers pool. Storefront engine only.
	var mountCustomerAuthRoutes func(*gin.Engine)
	if cfg.AuthRoutesEnabled && cfg.IdentityProvider == "cognito" && (m == mode.Storefront || m == mode.Both) {
		mountCustomerAuthRoutes, err = setupCustomerAuthRoutes(cfg, conn, log)
		if err != nil {
			log.Error("customer auth routes", "err", err)
			os.Exit(1)
		}
		log.Info("auth: shopper sign-in routes mounted")
	}

	// Construct Gin engine(s) per MODE.
	healthHandler := health.New(conn)

	var srv *http.Server
	switch m {
	case mode.Both:
		// Single engine for local dev: both admin and storefront route
		// groups mount on one port so a developer can curl either without
		// running two processes.
		r := httpserver.MergedForBoth(cfg.Env, log)
		r.Use(otelgin.Middleware(otelServiceName))
		r.MaxMultipartMemory = 100 << 20 // 100 MB for CSV uploads
		healthHandler.Register(r)
		r.GET("/api/v1/maintenance", maint.Handler())
		if mountAuthRoutes != nil {
			mountAuthRoutes(r)
		}
		admin.RegisterAdmin(r.Group("/api/v1"), adminDeps)
		adminRouter.Handler = r
		admin.RegisterAdminMobile(r.Group("/api/v1"), mobileDeps)
		var tenantDirectoryClient platformadmin.TenantDirectory
		var onboardingFunnelClient platformadmin.OnboardingFunnel
		var estateCountsClient platformadmin.EstateCounts
		var tenantLifecycleClient platformadmin.TenantLifecycle
		var tenantTeardownClient platformadmin.TenantTeardown
		var estateUsersClient platformadmin.EstateUserDirectory
		if cfg.PlatformAPIURL != "" {
			tenantDirectoryClient = tenantdirectory.NewClient(
				cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
			estateUsersClient = estateuserdir.NewClient(
				cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
			onboardingFunnelClient = onboardingfunnel.NewClient(
				cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
			estateCountsClient = estatecounts.NewClient(
				cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
			// One construction, assigned to both interfaces: the
			// TenantLifecycle interface Register uses for suspend/unsuspend
			// doesn't include Teardown, so purge needs the concrete client
			// too. Assigning only inside this block (rather than declaring
			// a *tenantlifecycle.Client at outer scope and handing it to
			// both fields unconditionally) keeps tenantTeardownClient a
			// TRUE nil interface when PlatformAPIURL is unset — a nil
			// *tenantlifecycle.Client assigned into an interface field is a
			// non-nil interface value, which would defeat Register's
			// TenantTeardown != nil mount guard (#323).
			lifecycleClient := tenantlifecycle.NewClient(
				cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
			tenantLifecycleClient = lifecycleClient
			tenantTeardownClient = lifecycleClient
		}
		platformSubscriptionRepo := subscription.NewRepository()
		platformadmin.Register(r.Group(platformadmin.MountPrefix), platformadmin.Deps{
			DB:                      conn,
			Repo:                    auditRepo,
			Logger:                  log,
			IAM:                     platformIAM,
			TenantDirectory:         tenantDirectoryClient,
			OnboardingFunnel:        onboardingFunnelClient,
			EstateCounts:            estateCountsClient,
			Subscriptions:           platformadmin.SubscriptionsFunc(trial.CountExpiring),
			Trials:                  platformadmin.TrialListerFunc(trial.ListExpiring),
			AllSubscriptions:        platformadmin.SubscriptionListerFunc(platformSubscriptionRepo.ListAllSubscriptions),
			TenantLifecycle:         tenantLifecycleClient,
			Emitter:                 auditEmitter,
			OnboardingRequests:      onboardingRequests(assistedSvc),
			TenantGateInvalidator:   tenantGateInvalidator(tenantGate),
			Tickets:                 ticketRepo,
			Notifications:           notificationRepo,
			Outbox:                  platformadmin.OutboxListerFunc(outbox.ListPlatform),
			OutboxWriter:            outbox.WriterFuncs{},
			TrialExtender:           trial.NewExtender(trialStripe),
			TenantDiscount:          tenantDiscounter,
			TenantTeardown:          tenantTeardownClient,
			Purger:                  tenantpurge.NewGormPurger(conn).WithReaper(purgeReaper),
			Inbox:                   inboxDep(newInboxAggregator(conn, onboardingFunnelClient, 0)),
			InboxItems:              inboxItemSource(newInboxAggregator(conn, onboardingFunnelClient, 0)),
			InboxActionExecutors:    inboxActionExecutors(migrationRepo, customerEraser),
			EstateUsers:             estateUsersClient,
			EmailSends:              platformadmin.EmailSendListerFunc(emaillog.ListPlatform),
			BreakGlass:              platformadmin.BreakGlassListerFunc(breakglass.ListPlatform),
			BreakGlassRotator:       breakGlassRotator,
			BreakGlassWriter:        breakGlassWriter,
			BreakGlassRateLimiter:   breakGlassWindowResetOrNil(breakGlassWindowReset),
			BreakGlassIPHMACKey:     breakglass.HMACKey(cfg.BreakGlassIPHMACKey),
			EmailTemplates:          templateStore,
			EmailTemplateRegistry:   templateLoader,
			EmailTemplateTestSender: templateTestSender,
			PriceCatalog:            newServingCatalogResolver(cfg, log),
			CatalogMode:             cfg.ConsoleCatalogMode,
		})
		if mountCustomerAuthRoutes != nil {
			mountCustomerAuthRoutes(r)
		}
		storefront.RegisterStorefront(r.Group("/api/v1"), storefrontDeps)
		public.RegisterPublic(r.Group("/api/v1"), public.PublicDeps{
			SSOLoginHandler:           ssoLoginHandler,
			DelhiveryWebhookHandler:   delhiveryWebhookHandler,
			JournalSubscribeHandler:   journalSubscribeHandler,
			JournalUnsubscribeHandler: journalUnsubscribeHandler,
		})
		if brandingSeeder != nil {
			brandingSeeder.Register(r.Group("/api/v1/test"))
		}
		if pubsubPushHandler != nil {
			// Public path (OIDC-verified in-handler) — Pub/Sub push delivery.
			r.POST("/pubsub/merchant-push", pubsubPushHandler)
		}
		if vendorHandler != nil {
			vendorHandler.RegisterRoutes(r.Group("/internal"), cfg.InternalAuthSecret)
		}
		// Email templates registry (B1f) — refresh + test-send.
		templateHandler.Register(r.Group("/internal"), cfg.InternalAuthSecret)
		// Super-admin domain re-verify + cert-refresh actions.
		internalDomainsHandler.Register(r.Group("/internal"), cfg.InternalAuthSecret)
		// Mirror of platform_api.stores so admin/storefront slug lookups
		// don't cross-service-call platform-api on every request. Called
		// by platform-api at onboarding completion (parallel to
		// EnsureSelfVendor). See internal_handler.go for idempotency.
		stores.NewInternalHandler(domainStoresRepo).
			RegisterRoutes(r.Group("/internal"), cfg.InternalAuthSecret)
		// Onboarding's subscription callback — what makes the 90-day trial
		// start at signup rather than when a merchant happens to open the
		// Billing page (#827). Mounted on BOTH engines via the same method,
		// so MODE=admin (production) and local mode.Both cannot drift the
		// way #323 found they had.
		//
		// Its Service needs no Stripe client, which is the point of #827's
		// split: starting a trial is a database write, not a payment-provider
		// call, so this route cannot be taken down by a billing key.
		subscription.NewInternalHandler(
			subscription.NewService(subscription.ServiceConfig{
				DB: conn, Repo: subscription.NewRepository(), Logger: log,
			})).
			// Promo redemption at signup (#620). Its promo.Service DOES need
			// the trial extender — a code that grants days and cannot deliver
			// them is refused, not silently ignored (#825).
			WithPromo(signupPromoAdapter{svc: promo.NewService(conn, promo.NewRepository(), nil, log).
				WithTrialExtender(trial.NewExtender(promoTrialStripe(billingStripeClient)))}).
			WithPromoAudit(signupPromoAuditAdapter{emitter: auditEmitter}).
			RegisterRoutes(r.Group("/internal"), cfg.InternalAuthSecret)
		// CSM fast-path review action — POST /internal/csm/migration-fast-path/
		// :id/review. Was implemented and tested but never mounted (#281);
		// mounted here and on the mode.Admin engine below via the same
		// RegisterInternalRoutes method so the two engines can't drift (#323).
		if migrationHandler != nil {
			migrationHandler.RegisterInternalRoutes(r.Group("/internal"), cfg.InternalAuthSecret)
		}
		// Provider delivery events for outbound mail (#348B). NOT under
		// /internal: the caller is Resend and holds no internal secret. It
		// authenticates with the signature in svix-signature, verified over
		// the RAW body. Mounted unconditionally — with no secret configured
		// it answers 503 not_configured, which is diagnosable, rather than
		// 404, which reads as a wrong URL (the failure #280 shipped).
		if conn != nil {
			emailevents.NewHandler(
				emailevents.NewApplier(conn, log), cfg.ResendWebhookSecret, log,
			).Register(r.Group(""))
		}
		// Cross-service audit ingest — auth-bff posts login/logout,
		// platform-api posts staff invite/accept/revoke. Mounted on the
		// existing /internal namespace gated by X-Internal-Auth.
		internalsvc.NewAuditIngestHandler(auditEmitter, domainStoresRepo, log).
			Register(r.Group("/internal"), cfg.AuditIngestSecret)
		// P12 — storefront-gate Cloudflare Worker reads this endpoint at
		// the edge to decide closed-page vs pass-through (§5.4).
		internalsvc.NewStorefrontStatusHandler(conn).
			Register(r.Group("/internal"), cfg.AuditIngestSecret)
		// Custom-domain takeover — admin + storefront middleware read
		// this to decide whether `*.mark8ly.com` URLs for a slug should
		// 301 to the merchant's verified custom domain.
		internalsvc.NewStoreActiveDomainHandler(conn).
			Register(r.Group("/internal"), cfg.AuditIngestSecret)
		internalsvc.NewWatermarkSourceHandler(conn, cfg.MediaPublicBaseURL).
			Register(r.Group("/internal"), cfg.InternalAuthSecret)
		// Tenant hard-delete — platform-api's outbox drainer POSTs here to
		// run the destructive purge of a tenant's marketplace-api domain
		// data (see internal/tenantpurge). Purge is idempotent, so replay
		// on drainer retry is safe.
		// Gated by InternalAuthSecret (MARKETPLACE_INTERNAL_AUTH_SECRET) —
		// must match what VendorClient.PurgeTenant signs with, NOT
		// AuditIngestSecret (different caller, different secret).
		internalsvc.NewTenantPurgeHandler(func(ctx context.Context, tenantID string, storeIDs []string) error {
			_, err := tenantpurge.PurgeWithReaper(ctx, conn, tenantID, storeIDs, purgeReaper)
			return err
		}).Register(r.Group("/internal"), cfg.InternalAuthSecret)
		internalsvc.NewTenantCountHandler(tenantCounts(conn)).Register(r.Group("/internal"), cfg.InternalAuthSecret)
		internalsvc.NewBillingEmailHandler(tenantBillingEmailFn(conn, cfg.StripeBillingSecretKey, billingStripeClient)).Register(r.Group("/internal"), cfg.InternalAuthSecret)
		if shippitWebhook != nil {
			r.POST("/webhooks/shippit/:connection", shippitWebhook)
		}
		if stripeBillingWebhookHandler != nil {
			r.POST("/webhooks/stripe-billing", stripeBillingWebhookHandler)
		}
		srv = newHTTPServer(cfg.HTTPPort, withPlatform(r, platformHandler))
	case mode.Admin, mode.Storefront:
		e := httpserver.New(cfg.Env, m, log)
		engine := e.Admin
		if m == mode.Storefront {
			engine = e.Storefront
		}
		engine.Use(otelgin.Middleware(otelServiceName))
		engine.MaxMultipartMemory = 100 << 20 // 100 MB for CSV uploads
		healthHandler.Register(engine)
		engine.GET("/api/v1/maintenance", maint.Handler())
		if m == mode.Admin {
			if mountAuthRoutes != nil {
				mountAuthRoutes(engine)
			}
			admin.RegisterAdmin(engine.Group("/api/v1"), adminDeps)
			adminRouter.Handler = engine
			if aiWorker != nil {
				// The Lambda Web Adapter's pass-through path for the queue's events. The worker has no URL.
				engine.POST("/events", gin.WrapH(aiWorker))
			}
			admin.RegisterAdminMobile(engine.Group("/api/v1"), mobileDeps)
			var tenantDirectoryClient platformadmin.TenantDirectory
			var onboardingFunnelClient platformadmin.OnboardingFunnel
			var estateCountsClient platformadmin.EstateCounts
			var tenantLifecycleClient platformadmin.TenantLifecycle
			var tenantTeardownClient platformadmin.TenantTeardown
			var estateUsersClient platformadmin.EstateUserDirectory
			if cfg.PlatformAPIURL != "" {
				tenantDirectoryClient = tenantdirectory.NewClient(
					cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
				estateUsersClient = estateuserdir.NewClient(
					cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
				onboardingFunnelClient = onboardingfunnel.NewClient(
					cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
				estateCountsClient = estatecounts.NewClient(
					cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
				// One construction, assigned to both interfaces — see the
				// matching comment on the mode.Both branch above for why a
				// nil *tenantlifecycle.Client must never reach
				// tenantTeardownClient unconditionally (#323).
				lifecycleClient := tenantlifecycle.NewClient(
					cfg.PlatformAPIURL, cfg.PlatformAPISecret, nil)
				tenantLifecycleClient = lifecycleClient
				tenantTeardownClient = lifecycleClient
			}
			platformSubscriptionRepo := subscription.NewRepository()
			platformadmin.Register(engine.Group(platformadmin.MountPrefix), platformadmin.Deps{
				DB:                      conn,
				Repo:                    auditRepo,
				Logger:                  log,
				IAM:                     platformIAM,
				TenantDirectory:         tenantDirectoryClient,
				OnboardingFunnel:        onboardingFunnelClient,
				EstateCounts:            estateCountsClient,
				Subscriptions:           platformadmin.SubscriptionsFunc(trial.CountExpiring),
				Trials:                  platformadmin.TrialListerFunc(trial.ListExpiring),
				AllSubscriptions:        platformadmin.SubscriptionListerFunc(platformSubscriptionRepo.ListAllSubscriptions),
				TenantLifecycle:         tenantLifecycleClient,
				Emitter:                 auditEmitter,
				OnboardingRequests:      onboardingRequests(assistedSvc),
				TenantGateInvalidator:   tenantGateInvalidator(tenantGate),
				Tickets:                 ticketRepo,
				Notifications:           notificationRepo,
				Outbox:                  platformadmin.OutboxListerFunc(outbox.ListPlatform),
				OutboxWriter:            outbox.WriterFuncs{},
				TrialExtender:           trial.NewExtender(trialStripe),
				TenantDiscount:          tenantDiscounter,
				TenantTeardown:          tenantTeardownClient,
				Purger:                  tenantpurge.NewGormPurger(conn).WithReaper(purgeReaper),
				Inbox:                   inboxDep(newInboxAggregator(conn, onboardingFunnelClient, 0)),
				InboxItems:              inboxItemSource(newInboxAggregator(conn, onboardingFunnelClient, 0)),
				InboxActionExecutors:    inboxActionExecutors(migrationRepo, customerEraser),
				EstateUsers:             estateUsersClient,
				EmailSends:              platformadmin.EmailSendListerFunc(emaillog.ListPlatform),
				BreakGlass:              platformadmin.BreakGlassListerFunc(breakglass.ListPlatform),
				BreakGlassRotator:       breakGlassRotator,
				BreakGlassWriter:        breakGlassWriter,
				BreakGlassRateLimiter:   breakGlassWindowResetOrNil(breakGlassWindowReset),
				BreakGlassIPHMACKey:     breakglass.HMACKey(cfg.BreakGlassIPHMACKey),
				EmailTemplates:          templateStore,
				EmailTemplateRegistry:   templateLoader,
				EmailTemplateTestSender: templateTestSender,
				PriceCatalog:            newServingCatalogResolver(cfg, log),
				CatalogMode:             cfg.ConsoleCatalogMode,
			})
			// Public Delhivery webhook receiver. Mounted on the admin
			// engine because the merchant-configured URL points at the
			// admin hostname (playwrite-test-admin.mark8ly.com) and the
			// handler shares shipments/secrets wiring with the admin
			// ShipmentsHandler.
			public.RegisterPublic(engine.Group("/api/v1"), public.PublicDeps{
				DelhiveryWebhookHandler:   delhiveryWebhookHandler,
				JournalSubscribeHandler:   journalSubscribeHandler,
				JournalUnsubscribeHandler: journalUnsubscribeHandler,
			})
			if countryPublicHandler != nil {
				engine.GET("/api/v1/public/supported-countries", countryPublicHandler.ListSupported)
			}
			if pubsubPushHandler != nil {
				// Public path (OIDC-verified in-handler) — Pub/Sub push delivery.
				engine.POST("/pubsub/merchant-push", pubsubPushHandler)
			}
			if vendorHandler != nil {
				vendorHandler.RegisterRoutes(engine.Group("/internal"), cfg.InternalAuthSecret)
			}
			// Email templates registry (B1f) — refresh + test-send.
			// Admin-only because tesserix-home authors templates and
			// pings exactly one URL per database. Storefront's loader
			// ages its cache out via the 5-min TTL, which is acceptable
			// for runtime sends.
			templateHandler.Register(engine.Group("/internal"), cfg.InternalAuthSecret)
			// Super-admin domain re-verify + cert-refresh actions.
			internalDomainsHandler.Register(engine.Group("/internal"), cfg.InternalAuthSecret)
			// Mirror of platform_api.stores. See main mode-Both branch
			// above for context. Admin engine only — storefront never
			// writes stores.
			stores.NewInternalHandler(domainStoresRepo).
				RegisterRoutes(engine.Group("/internal"), cfg.InternalAuthSecret)
			// Onboarding's subscription callback — what makes the 90-day trial
			// start at signup rather than when a merchant happens to open the
			// Billing page (#827). Mounted on BOTH engines via the same method,
			// so MODE=admin (production) and local mode.Both cannot drift the
			// way #323 found they had.
			//
			// No Stripe client — see the mode-Both mount above.
			subscription.NewInternalHandler(
				subscription.NewService(subscription.ServiceConfig{
					DB: conn, Repo: subscription.NewRepository(), Logger: log,
				})).
				// See the mode-Both mount above.
				WithPromo(signupPromoAdapter{svc: promo.NewService(conn, promo.NewRepository(), nil, log).
					WithTrialExtender(trial.NewExtender(promoTrialStripe(billingStripeClient)))}).
				WithPromoAudit(signupPromoAuditAdapter{emitter: auditEmitter}).
				RegisterRoutes(engine.Group("/internal"), cfg.InternalAuthSecret)
			// CSM fast-path review action — mirrors the mode.Both mount
			// above via the same RegisterInternalRoutes method, so
			// MODE=admin (production) and local mode.Both dev never drift
			// on this route (#281, #323).
			if migrationHandler != nil {
				migrationHandler.RegisterInternalRoutes(engine.Group("/internal"), cfg.InternalAuthSecret)
			}
			// Provider delivery events (#348B) — mirrors the mount above so
			// the two engines cannot drift (#323).
			if conn != nil {
				emailevents.NewHandler(
					emailevents.NewApplier(conn, log), cfg.ResendWebhookSecret, log,
				).Register(engine.Group(""))
			}
			// Audit ingest is admin-only because the audit_logs read
			// endpoint also lives on the admin engine — keeping write
			// + read on the same pod simplifies ops and keeps the
			// storefront engine's surface area small.
			internalsvc.NewAuditIngestHandler(auditEmitter, domainStoresRepo, log).
				Register(engine.Group("/internal"), cfg.AuditIngestSecret)
			// P12 — storefront-gate Cloudflare Worker hits this endpoint
			// (mounted on admin pod since it reads cross-tenant rows the
			// storefront pod doesn't otherwise serve).
			internalsvc.NewStorefrontStatusHandler(conn).
				Register(engine.Group("/internal"), cfg.AuditIngestSecret)
			// Custom-domain takeover — wired on both engines so admin
			// + storefront middlewares can hit whichever pod is local.
			internalsvc.NewStoreActiveDomainHandler(conn).
				Register(engine.Group("/internal"), cfg.AuditIngestSecret)
			// Tenant hard-delete — platform-api's outbox drainer POSTs here
			// to run the destructive purge of a tenant's marketplace-api
			// domain data (see internal/tenantpurge). Admin-only, matching
			// the audit-ingest placement above. Purge is idempotent, so
			// replay on drainer retry is safe.
			// Gated by InternalAuthSecret (MARKETPLACE_INTERNAL_AUTH_SECRET) —
			// must match what VendorClient.PurgeTenant signs with, NOT
			// AuditIngestSecret (different caller, different secret).
			internalsvc.NewTenantPurgeHandler(func(ctx context.Context, tenantID string, storeIDs []string) error {
				_, err := tenantpurge.PurgeWithReaper(ctx, conn, tenantID, storeIDs, purgeReaper)
				return err
			}).Register(engine.Group("/internal"), cfg.InternalAuthSecret)
			internalsvc.NewTenantCountHandler(tenantCounts(conn)).Register(engine.Group("/internal"), cfg.InternalAuthSecret)
			internalsvc.NewBillingEmailHandler(tenantBillingEmailFn(conn, cfg.StripeBillingSecretKey, billingStripeClient)).Register(engine.Group("/internal"), cfg.InternalAuthSecret)
			// Reverse custom-domain lookup (domain → slug). The admin
			// middleware uses this to verify a custom-admin host
			// (admin.<merchant>) before rendering. Originally only the
			// storefront engine had it, so admin → admin-flavor calls
			// 404'd and the custom-domain admin URL was unreachable.
			engine.GET("/api/v1/storefront/resolve-domain", domainsHandler.ResolveDomain)
			if shippitWebhook != nil {
				engine.POST("/webhooks/shippit/:connection", shippitWebhook)
			}
			if stripeBillingWebhookHandler != nil {
				engine.POST("/webhooks/stripe-billing", stripeBillingWebhookHandler)
			}
		}
		if m == mode.Storefront {
			if mountCustomerAuthRoutes != nil {
				mountCustomerAuthRoutes(engine)
			}
			storefront.RegisterStorefront(engine.Group("/api/v1"), storefrontDeps)
			// Custom-domain takeover — storefront middleware queries
			// this on every slug-host request to decide whether to 301
			// to the merchant's verified custom domain.
			internalsvc.NewStoreActiveDomainHandler(conn).
				Register(engine.Group("/internal"), cfg.AuditIngestSecret)
			// Storefront image route reads the watermark source + version here.
			internalsvc.NewWatermarkSourceHandler(conn, cfg.MediaPublicBaseURL).
				Register(engine.Group("/internal"), cfg.InternalAuthSecret)
		}
		srv = newHTTPServer(cfg.HTTPPort, withPlatform(engine, platformHandler))
	}

	// Start the server in a goroutine so we can signal-handle on the main.
	go func() {
		log.Info("listening", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("listen", "err", err)
			os.Exit(1)
		}
	}()

	// Prometheus scrape endpoint, on its own listener so the registry is not
	// reachable through the public ingress. A failure here must never take
	// the API down — an unscrapable service is a monitoring outage, not a
	// customer-facing one — so this logs and gives up rather than exiting.
	var metricsSrv *http.Server
	if cfg.MetricsPort > 0 && cfg.MetricsPort != cfg.HTTPPort {
		metricsSrv = newMetricsServer(cfg.MetricsPort)
		go func() {
			log.Info("metrics listening", slog.String("addr", metricsSrv.Addr))
			if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("metrics listen", "err", err)
			}
		}()
	} else {
		log.Warn("metrics endpoint disabled",
			slog.Int("metrics_port", cfg.MetricsPort),
			slog.Int("http_port", cfg.HTTPPort))
	}

	// Graceful shutdown on SIGINT/SIGTERM.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Info("shutting down")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if metricsSrv != nil {
		if err := metricsSrv.Shutdown(ctx); err != nil {
			log.Warn("metrics shutdown", "err", err)
		}
	}
	if err := srv.Shutdown(ctx); err != nil {
		log.Error("shutdown", "err", err)
		os.Exit(1)
	}
	publisherCancel()
	if publisherDone != nil {
		select {
		case <-publisherDone:
			log.Info("outbox publisher stopped")
		case <-time.After(5 * time.Second):
			log.Warn("outbox publisher did not stop in time")
		}
	}
	webhookCancel()
	if webhookDispatcherDone != nil {
		select {
		case <-webhookDispatcherDone:
			log.Info("webhook dispatcher stopped")
		case <-time.After(5 * time.Second):
			log.Warn("webhook dispatcher did not stop in time")
		}
	}
	if webhookWorkerDone != nil {
		select {
		case <-webhookWorkerDone:
			log.Info("webhook delivery worker stopped")
		case <-time.After(5 * time.Second):
			log.Warn("webhook delivery worker did not stop in time")
		}
	}
	workerCancel()
	if workerDone != nil {
		select {
		case <-workerDone:
			log.Info("csvjob: worker polling stopped")
		case <-time.After(5 * time.Second):
			log.Warn("csvjob: worker polling did not stop in time")
		}
	}
	if expiryWorkerDone != nil {
		select {
		case <-expiryWorkerDone:
			log.Info("loyalty: expiry worker stopped")
		case <-time.After(5 * time.Second):
			log.Warn("loyalty: expiry worker did not stop in time")
		}
	}
	if campaignWorkerDone != nil {
		select {
		case <-campaignWorkerDone:
			log.Info("campaign: send worker stopped")
		case <-time.After(5 * time.Second):
			log.Warn("campaign: send worker did not stop in time")
		}
	}
	if auditEmitter != nil {
		// audit.WriteTimeout PLUS head-room, not a bare 5s that happens to
		// match it. `Stop` is best-effort: it waits for the workers or this
		// deadline, whichever comes first, and on the deadline it logs
		// "in-flight events may be lost" and returns. A budget EQUAL to the
		// write timeout leaves no margin — Stop's clock starts here, while the
		// write it is waiting on began earlier and may legitimately consume
		// its full budget — so a healthy write can still be in flight when
		// this expires and the row is dropped on shutdown. mark8ly#804.
		stopCtx, stopCancel := context.WithTimeout(context.Background(), audit.WriteTimeout+time.Second)
		auditEmitter.Stop(stopCtx)
		stopCancel()
		log.Info("audit emitter stopped")
	}
	log.Info("bye")
}

// k8sprovAdapter bridges the concrete *k8sprov.Provisioner to the
// domain.Provisioner interface so the domain package doesn't import
// the k8sprov package (avoids a large transitive client-go import in
// unit tests + keeps the boundary clean).
type k8sprovAdapter struct{ p *k8sprov.Provisioner }

func (a k8sprovAdapter) Provision(ctx context.Context, domainName string) (*domain.ProvisionResult, error) {
	res, err := a.p.Provision(ctx, domainName)
	if err != nil {
		return nil, err
	}
	return &domain.ProvisionResult{CertSecretName: res.CertSecretName}, nil
}

func (a k8sprovAdapter) Deprovision(ctx context.Context, domainName string) error {
	return a.p.Deprovision(ctx, domainName)
}

func (a k8sprovAdapter) CertStatus(ctx context.Context, domainName string) (bool, string, error) {
	return a.p.CertStatus(ctx, domainName)
}

// domainSecretsAdapter wraps the carriersecrets.Store so it can satisfy
// domain.SecretStore. Both interfaces are minimal Put/Get/Destroy
// surfaces; the only difference is the Scope type (carriersecrets has
// its own struct, domain has its own). This adapter translates one
// scope to the other so the domain package doesn't have to import
// carriersecrets directly.
type domainSecretsAdapter struct {
	inner carriersecrets.Store
}

func (a domainSecretsAdapter) Put(ctx context.Context, scope domain.SecretScope, plaintext string) (string, error) {
	return a.inner.Put(ctx, carriersecrets.Scope{
		TenantID: scope.TenantID,
		Domain:   scope.Domain,
		Provider: scope.Provider,
		Field:    scope.Field,
	}, plaintext)
}

func (a domainSecretsAdapter) Get(ctx context.Context, reference string) (string, error) {
	return a.inner.Get(ctx, reference)
}

func (a domainSecretsAdapter) Destroy(ctx context.Context, reference string) error {
	return a.inner.Destroy(ctx, reference)
}

// onboardingRequests keeps a missing service a true nil interface so Register leaves the routes unmounted.
func onboardingRequests(s *assistedonboarding.Service) platformadmin.OnboardingRequestService {
	if s == nil {
		return nil
	}
	return s
}

// breakGlassWindowResetOrNil returns w as the platformadmin interface, or a
// genuine nil interface when w is nil.
//
// Assigning a nil *breakglass.CompositeWindow straight into an interface
// field would produce a NON-nil interface wrapping a nil pointer, and
// platformadmin's clear-lockout nil-check (`if h.rateLimiter != nil`) would
// pass — then call Reset on nil. The interface's own doc comment asks callers
// to avoid exactly this; this helper is where that promise is kept.
func breakGlassWindowResetOrNil(w *breakglass.CompositeWindow) platformadmin.BreakGlassRateLimiter {
	if w == nil {
		return nil
	}
	return w
}

// tenantCounts binds tenantpurge.Count for the internal purge-preview endpoint,
// flattened to table → rows.
func tenantCounts(conn *gorm.DB) func(ctx context.Context, tenantID string, storeIDs []string) (map[string]int64, error) {
	return func(ctx context.Context, tenantID string, storeIDs []string) (map[string]int64, error) {
		rep, err := tenantpurge.Count(ctx, conn, tenantID, storeIDs)
		if err != nil {
			return nil, err
		}
		tables := make(map[string]int64, len(rep.Tables))
		for _, t := range rep.Tables {
			tables[t.Table] += t.RowsDeleted
		}
		return tables, nil
	}
}

// lateHandler serves through a handler assigned after construction.
type lateHandler struct{ Handler http.Handler }

func (l *lateHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if l.Handler == nil {
		http.Error(w, "admin router not ready", http.StatusServiceUnavailable)
		return
	}
	l.Handler.ServeHTTP(w, r)
}

// tenantBillingEmailFn binds the ownership-transfer billing-email update
// (#1699) to the db and, when Stripe billing is configured, a Stripe
// client. It builds its own client when this mode has not.
func tenantBillingEmailFn(conn *gorm.DB, stripeKey string, sc *billingstripe.Client) func(ctx context.Context, tenantID, email string) error {
	if sc == nil && stripeKey != "" {
		sc = billingstripe.New(stripeKey)
	}
	var stripeUpdate func(ctx context.Context, customerID, email string) error
	if sc != nil {
		stripeUpdate = func(ctx context.Context, customerID, email string) error {
			return billingstripe.UpdateCustomerEmail(ctx, sc, customerID, email)
		}
	}
	return func(ctx context.Context, tenantID, email string) error {
		return subscription.UpdateTenantBillingEmail(ctx, conn, stripeUpdate, tenantID, email)
	}
}
