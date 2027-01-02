// Package config loads runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"

	"github.com/mark8ly/marketplace-api/internal/mode"
)

// Config holds all runtime configuration for marketplace-api.
//
// MODE selects which Gin engine(s) the binary constructs — see
// internal/mode. Default is "both" for local dev. Knative Services in
// the infra repo set this explicitly per service.
type Config struct {
	StationProvisionerURL string `envconfig:"SHIPSTATION_PROVISIONER_URL"`
	StationStage          string `envconfig:"SHIP_STAGE"`
	ManualDelivery        bool   `envconfig:"MANUAL_DELIVERY" default:"true"`
	ShippitStoreID        string `envconfig:"SHIPPIT_STORE_ID"`
	ShippitProvisionerURL string `envconfig:"SHIPPIT_PROVISIONER_URL"`
	ShippitReaderRole     string `envconfig:"SHIPPIT_READER_ROLE"`
	Env                   string `envconfig:"ENV" default:"dev"`
	Mode                  string `envconfig:"MODE" default:"both"`
	// RunWorkers starts the background loops and crons. On AWS the HTTP API runs on
	// Lambda with RUN_WORKERS=false (a frozen Lambda cannot run loops) and one
	// always-on task runs them with the default true.
	RunWorkers bool `envconfig:"RUN_WORKERS" default:"true"`

	// PlatformEnabled serves the former platform-api (signup, tenants, stores, staff) from this
	// process under /platform, with its tables in the "platform" schema of this database. Off by
	// default so GKE, which still runs platform-api separately, is unchanged.
	PlatformEnabled bool   `envconfig:"PLATFORM_ENABLED" default:"false"`
	HTTPPort        int    `envconfig:"HTTP_PORT" default:"8087"`
	DatabaseURL     string `envconfig:"DATABASE_URL" required:"true"`
	// AuthzBackend picks where roles live: "fga" (OpenFGA, GKE) or "postgres" (the
	// tenant_members/store_members tables, AWS). MARKETPLACE_FGA_API_URL is required only for fga.
	AuthzBackend string `envconfig:"AUTHZ_BACKEND" default:"fga"`
	FGAAPIURL    string `envconfig:"MARKETPLACE_FGA_API_URL"`
	// InternalAuthSecret guards the internal-trust header auth used by the
	// admin route group. Empty disables the shared-secret check — fine for
	// local dev and test; production wiring sets this via ExternalSecret.
	InternalAuthSecret string `envconfig:"MARKETPLACE_INTERNAL_AUTH_SECRET" default:""`
	// GCSBucket, when non-empty, switches the media uploader from the
	// dev FakeUploader to a real GCS-backed implementation. Empty keeps
	// `make dev` working without GCS credentials.
	GCSBucket string `envconfig:"MARKETPLACE_GCS_BUCKET" default:""`
	// PrivateGCSBucket holds BUYER-supplied artwork (#963) and must NOT be
	// the same bucket as GCSBucket.
	//
	// Objects in GCSBucket are served from storage.googleapis.com and are
	// public-read — that is how product images reach shoppers. A
	// photograph a buyer uploads for a figurine is a different category of
	// object, and under uniform bucket-level access a "private prefix" in
	// a public bucket is not private.
	//
	// Empty DISABLES buyer uploads: the endpoints return 501 rather than
	// falling back to the public bucket. Failing closed is the whole point
	// — a fallback would put a photograph of someone's child somewhere
	// anyone holding the URL could read, which is exactly the outcome a
	// separate bucket exists to prevent. See #960.
	PrivateGCSBucket string `envconfig:"MARKETPLACE_PRIVATE_GCS_BUCKET" default:""`
	// GCSSignerSAEmail is the service-account email used to sign V4 GCS
	// upload URLs via the IAM Credentials API. Required on GKE Workload
	// Identity, where Application Default Credentials do not include a
	// private key. When empty, the storage client falls back to ADC and
	// signing will fail with "signedURL: cannot sign…" if no key is
	// embedded in credentials. Set to the SA the workload runs as.
	GCSSignerSAEmail string `envconfig:"MARKETPLACE_GCS_SIGNER_SA_EMAIL" default:""`
	// MediaStore picks the object store behind both media buckets: "gcs"
	// (GKE) or "s3" (AWS, with MARKETPLACE_S3_BUCKET and
	// MARKETPLACE_PRIVATE_S3_BUCKET). The private-bucket rules above apply
	// to either store.
	MediaStore      string `envconfig:"MARKETPLACE_MEDIA_STORE" default:"gcs"`
	S3Bucket        string `envconfig:"MARKETPLACE_S3_BUCKET" default:""`
	PrivateS3Bucket string `envconfig:"MARKETPLACE_PRIVATE_S3_BUCKET" default:""`
	// S3PathStyle addresses buckets as host/bucket/key: needed by local S3 stand-ins (AWS_ENDPOINT_URL_S3), never set on AWS.
	S3PathStyle bool `envconfig:"MARKETPLACE_S3_PATH_STYLE" default:"false"`
	// MediaPublicBaseURL is the externally-reachable URL prefix that the
	// service prepends to a storage_key when persisting product_media.url.
	// Examples:
	//   - https://cdn.mark8ly.com                                        (Cloudflare-fronted)
	//   - https://storage.googleapis.com/tesseracthub-480811-mark8ly-media (direct GCS)
	// When empty, the URL persisted on product_media is left as the raw
	// storage_key (legacy behavior).
	MediaPublicBaseURL string `envconfig:"MARKETPLACE_MEDIA_PUBLIC_BASE_URL" default:""`
	// MediaCacheControl is the Cache-Control header stamped on uploaded
	// product-media objects after finalize. The default is safe because
	// keys are content-addressed (hash + filename) and therefore
	// effectively immutable.
	MediaCacheControl string `envconfig:"MARKETPLACE_MEDIA_CACHE_CONTROL" default:"public, max-age=31536000, immutable"`
	// PlatformAPIURL, when non-empty, switches StoreMiddleware from the
	// dev stub client to a real HTTP client against platform-api's
	// /internal/stores endpoint. Empty keeps the stub wired.
	PlatformAPIURL string `envconfig:"MARKETPLACE_PLATFORM_API_URL" default:""`
	// PlatformAPISecret is sent as X-Internal-Auth on calls to
	// platform-api. Empty disables the header (fine when Istio network
	// policy is the only gate).
	PlatformAPISecret string `envconfig:"MARKETPLACE_PLATFORM_API_SECRET" default:""`
	// StorefrontKey, when non-empty, gates the storefront route group with
	// a shared-secret X-Storefront-Key header. Empty disables the check —
	// fine for local dev and tests; production wiring sets this via
	// ExternalSecret.
	StorefrontKey string `envconfig:"MARKETPLACE_STOREFRONT_KEY" default:""`
	// CustomerSessionSecret is the HMAC key used to validate auth-bff
	// session cookies. When empty, OptionalCustomerAuth always yields
	// guest context — fine for local dev without auth-bff.
	CustomerSessionSecret string `envconfig:"CUSTOMER_SESSION_SECRET" default:""`

	// S1 — auth-bff URL for MFA/session proxying.
	AuthBFFURL string `envconfig:"AUTH_BFF_URL" default:""`

	// MobileIDPReturnURL is the https page Zitadel redirects the browser
	// back to at the end of a mobile "Continue with Google" (#686 item 1).
	// It must be an ADMIN-allowlisted host on auth-bff — Zitadel does not
	// validate successUrl at all, and auth-bff's allowlist is the entire
	// control against handing a completed admin sign-in elsewhere.
	//
	// It cannot be the app's own mark8ly-admin:// scheme: auth-bff's
	// ValidateReturnURL requires https. The configured page is a bridge
	// that 302s to the custom scheme with the query preserved.
	//
	// Defaulted rather than required so this ships without a chart change
	// — adding a REQUIRED env var would make the deploy order matter.
	MobileIDPReturnURL string `envconfig:"MOBILE_IDP_RETURN_URL" default:"https://admin.mark8ly.com/auth/idp/mobile"`
	// S3 — Stripe Billing keys + webhook / orphan cron config.
	StripeBillingSecretKey string `envconfig:"STRIPE_BILLING_SECRET_KEY" default:""`
	// Product analytics (PostHog). The public write-only project key, as the web apps use;
	// empty sends nothing.
	PostHogKey                 string `envconfig:"POSTHOG_KEY" default:""`
	PostHogHost                string `envconfig:"POSTHOG_HOST" default:""`
	PostHogEnvironment         string `envconfig:"POSTHOG_ENVIRONMENT" default:""`
	StripeBillingWebhookSecret string `envconfig:"STRIPE_BILLING_WEBHOOK_SECRET" default:""`

	// Stripe Connect (sellers connect their own Stripe account by OAuth).
	// The platform secret key, the OAuth client id (ca_…) and the Connect
	// webhook endpoint's signing secret, all from SSM. Connect is off until
	// all three are set.
	StripeConnectSecretKey     string `envconfig:"STRIPE_CONNECT_SECRET_KEY" default:""`
	StripeConnectClientID      string `envconfig:"STRIPE_CONNECT_CLIENT_ID" default:""`
	StripeConnectWebhookSecret string `envconfig:"STRIPE_CONNECT_WEBHOOK_SECRET" default:""`

	// Connect with Square: the platform Square application's id and secret
	// and its webhook subscription's signature key, all from SSM. A sandbox
	// application id (sandbox-…) means Square's sandbox. Off until all three are set.
	SquareAppID               string `envconfig:"SQUARE_APP_ID" default:""`
	SquareAppSecret           string `envconfig:"SQUARE_APP_SECRET" default:""`
	SquareWebhookSignatureKey string `envconfig:"SQUARE_WEBHOOK_SIGNATURE_KEY" default:""`

	// Plan-catalog read from Tesserix platform-api (#304). The console
	// publishes the catalog and platform-api serves it; these configure the
	// parallel run that compares it against the one compiled into
	// internal/billing/pricing, ahead of the cutover.
	//
	// The URL is platform-api's IAM-only Lambda function URL. Requests are
	// SigV4-signed with this process's own AWS role, so there is no
	// credential to configure here.
	//
	// ALL OF THESE ARE OPTIONAL BY DESIGN. Unset, no catalog read is
	// attempted and prices come from the compiled catalog exactly as they do
	// today — BACKLOG §P requires that nothing on a customer payment path
	// depend on platform-api being reachable, and an unconfigured deploy is
	// the strongest form of that guarantee.
	ConsoleCatalogURL string `envconfig:"CONSOLE_CATALOG_URL" default:""`
	// MaintenanceURL is platform-api's GET /v1/maintenance (#1576), polled by
	// the process that runs the workers (RUN_WORKERS) and stored for every
	// other one. Unset (development), maintenance mode is off.
	MaintenanceURL         string        `envconfig:"MAINTENANCE_URL" default:""`
	ConsoleCatalogMode     string        `envconfig:"CONSOLE_CATALOG_MODE" default:"test"`
	ConsoleCatalogInterval time.Duration `envconfig:"CONSOLE_CATALOG_INTERVAL" default:"15m"`
	// How long a fetched catalog stays fresh before the cache tries
	// platform-api again. Generous on purpose: the catalog changes a few times a
	// year, so a long TTL costs no correctness and keeps the console off
	// anything a customer waits on. A short TTL would not make prices more
	// current — it would only multiply the reads that can discover an
	// outage. Zero or negative takes consolecatalog.DefaultTTL.
	ConsoleCatalogCacheTTL time.Duration `envconfig:"CONSOLE_CATALOG_CACHE_TTL" default:"6h"`

	// Promo-catalog ingest (#726). The console owns promo-code definitions,
	// platform-api serves them and mark8ly consumes them; this is the route
	// they are read from.
	//
	// ONLY THE URL IS NEW. Auth is the same SigV4 signing as the plan
	// catalog. CONSOLE_CATALOG_MODE and CONSOLE_CATALOG_INTERVAL likewise
	// apply to both reads.
	//
	// OPTIONAL BY DESIGN, like every setting above it. Unset, no ingest runs
	// and the service starts exactly as it did before — an unreachable
	// platform-api must never be able to fail startup, and any rows a
	// previous ingest wrote remain valid.
	ConsolePromoCatalogURL string `envconfig:"CONSOLE_PROMO_CATALOG_URL" default:""`

	// RESEND_WEBHOOK_SECRET verifies inbound provider delivery events
	// (#348B). Empty leaves the endpoint mounted but inert: it answers 503
	// not_configured rather than 404, so a missing secret is diagnosable
	// instead of looking like a wrong URL.
	ResendWebhookSecret     string        `envconfig:"RESEND_WEBHOOK_SECRET" default:""`
	StripeAllowedEventTypes []string      `envconfig:"STRIPE_ALLOWED_EVENT_TYPES" default:"checkout.session.completed,customer.subscription.updated,customer.subscription.deleted,invoice.paid,invoice.finalized,invoice.payment_failed,invoice.payment_action_required,customer.updated,charge.refunded,payment_method.attached,payment_method.detached,radar.early_fraud_warning.created,radar.early_fraud_warning.updated"`
	WebhookMaxBodyBytes     int64         `envconfig:"WEBHOOK_MAX_BODY_BYTES" default:"524288"`
	OrphanRetryMaxCount     int           `envconfig:"ORPHAN_RETRY_MAX_COUNT" default:"6"`
	OrphanRetryInterval     time.Duration `envconfig:"ORPHAN_RETRY_INTERVAL" default:"5m"`
	OrphanStaleThreshold    time.Duration `envconfig:"ORPHAN_STALE_THRESHOLD" default:"1h"`
	PagerDutyWebhookURL     string        `envconfig:"PAGERDUTY_WEBHOOK_URL" default:""`

	// AUDIT — shared secret gating /internal/audit-events. When empty,
	// the endpoint is permissive (dev convenience). Set to the SAME
	// non-empty value on auth-bff and platform-api to enforce
	// service-to-service auth on the audit ingest path. Deliberately
	// separate from InternalAuthSecret (which gates HeaderTrustAuth
	// across the entire admin surface and would require admin BFF
	// changes to enable safely).
	AuditIngestSecret string `envconfig:"AUDIT_INGEST_SECRET" default:""`

	// P0 — CORS allowed origins (comma-separated, storefront engine only).
	CORSAllowedOrigins string `envconfig:"CORS_ALLOWED_ORIGINS" default:"https://*.mark8ly.com"`
	// P0 — Encryption mode: "aes" for AES-256-GCM, "noop" for base64 dev stub.
	EncryptionMode string `envconfig:"ENCRYPTION_MODE" default:"noop"`
	// P0 — DEK for API key encryption (32-byte hex or base64). Required when
	// EncryptionMode=aes. In production, loaded from GCP Secret Manager.
	EncryptionKey string `envconfig:"ENCRYPTION_KEY" default:""`
	// P0 — Sentry DSN for error tracking. Empty disables Sentry.
	SentryDSN string `envconfig:"SENTRY_DSN" default:""`
	// P1 — Prometheus metrics port. 0 disables the metrics server.
	MetricsPort int `envconfig:"METRICS_PORT" default:"9090"`

	// Marketing M4 — outbound email dispatch (campaigns + transactional).
	// EMAIL_PRIMARY_PROVIDER orders the provider chain ("resend" or
	// "sendgrid", or a comma-separated preference list); every other
	// configured provider becomes a per-message fallback. When all keys
	// are empty, the shared sender (email.NewFromConfig) degrades to a
	// log-only transport so local/dev doesn't need a provider account.
	SendGridAPIKey       string `envconfig:"SENDGRID_API_KEY" default:""`
	ResendAPIKey         string `envconfig:"RESEND_API_KEY" default:""`
	EmailPrimaryProvider string `envconfig:"EMAIL_PRIMARY_PROVIDER" default:"sendgrid"`
	EmailFrom            string `envconfig:"EMAIL_FROM" default:"noreply@mark8ly.com"`
	// Campaign mail's own SES sender and configuration set (AWS workers only),
	// so campaigns carry their own sending reputation. Empty: campaigns send
	// from EMAIL_FROM through the shared chain as before.
	CampaignEmailFrom           string `envconfig:"CAMPAIGN_EMAIL_FROM" default:""`
	CampaignSESConfigurationSet string `envconfig:"CAMPAIGN_SES_CONFIGURATION_SET" default:""`
	// SQS queue subscribed to the SES bounce/complaint topic (AWS). Empty
	// disables the consumer; it runs only where RUN_WORKERS is true.
	MailEventsQueueURL string `envconfig:"MAIL_EVENTS_QUEUE_URL" default:""`

	// Support tickets — deep link in customer ticket emails points back
	// to the storefront's tickets page so the customer can resume the
	// case (`{host}/support/tickets/{ticket_number}`). Empty disables
	// the CTA but keeps the email body intact. For multi-store
	// deployments where each store has its own subdomain, use
	// StorefrontBaseURLTemplate instead and per-store render — for
	// the single-brand v1 setup this static host is sufficient.
	PublicStorefrontHost string `envconfig:"PUBLIC_STOREFRONT_HOST" default:""`

	// PublicAPIBaseURL is the externally reachable origin for this
	// service — the host Stripe must call back on. It is NOT the
	// storefront host: the Istio wildcard routes api.mark8ly.com to
	// marketplace-api and every other *.mark8ly.com to the Next.js
	// apps, so a webhook registered against a store's own domain 404s.
	//
	// Used to auto-provision each store's Stripe webhook endpoint.
	// Empty disables provisioning (and is logged) rather than
	// registering an endpoint at a URL that cannot receive events.
	PublicAPIBaseURL string `envconfig:"MARKETPLACE_PUBLIC_API_BASE_URL" default:"https://api.mark8ly.com"`

	// Marketing M2 — Storefront URL template for gift card delivery
	// emails. {slug} is substituted with the store slug. Empty disables
	// the "Shop storefront" CTA in gift card emails.
	StorefrontBaseURLTemplate string `envconfig:"STOREFRONT_BASE_URL_TEMPLATE" default:"https://{slug}.mark8ly.com"`
	// AdminBaseURLTemplate links merchant emails to the store's admin ({slug} substituted).
	// Empty omits the link.
	AdminBaseURLTemplate string `envconfig:"ADMIN_BASE_URL_TEMPLATE" default:""`

	// P7 — tax-ID validation (§19). NZTaxValidationEnabled gates the IRD
	// validator until counsel sign-off (§20.3); leave false in production
	// until legal approves. The remaining keys are per-registry secrets;
	// empty values mean "anonymous" for HMRC/VIES/ABN/ACRA (which permit
	// anonymous lookups) and "skip" for GSTN (token required in prod).
	NZTaxValidationEnabled bool `envconfig:"NZ_TAX_VALIDATION_ENABLED" default:"false"`
	// BillingWritesEnabled gates POST /billing/subscription and
	// POST /subscription/cancel. Default false: production runs a live Stripe
	// key while cancellation never reaches Stripe, so taking a real payment
	// today would bill a merchant who cannot cancel. See
	// handlers/admin.RequireBillingWrites.
	BillingWritesEnabled    bool   `envconfig:"BILLING_WRITES_ENABLED" default:"false"`
	GSTNAuthToken           string `envconfig:"GSTN_AUTH_TOKEN" default:""`
	ABNGUID                 string `envconfig:"AU_ABN_LOOKUP_GUID" default:""`
	TaxAttestationIPHashKey string `envconfig:"TAX_ATTESTATION_IP_HASH_KEY" default:""`

	// P14 — enterprise API key IP-hash key (§18.4). Same shape as the tax
	// attestation key but rotated independently; loaded from Secret Manager
	// in production. Empty disables IP hashing on last_used_ip_hash.
	APIKeyIPHashKey string `envconfig:"APIKEY_IP_HASH_KEY" default:""`

	// P15 — white-label mobile-app add-on lifecycle cron (spec §13.5).
	// Daily at 05:00 UTC advances sunset_scheduled rows through the
	// day 7/30/60/90 teardown.
	WhiteLabelLifecycleCron string `envconfig:"WHITE_LABEL_LIFECYCLE_CRON" default:"0 5 * * *"`

	// P15 — GCP project hosting the merchant_* Secret Manager secrets
	// referenced by internal/billing/appcreds. Empty = use the same
	// project as ADC's default (GKE Workload Identity).
	AppCredsProjectID string `envconfig:"APPCREDS_PROJECT_ID" default:""`

	// AppSecretsSSMPrefix, when set, stores white-label app credentials and
	// break-glass logins as SSM SecureStrings under this prefix instead of
	// OpenBao (the AWS deployment).
	// Managed shipping metadata contains exact parameter names, never credentials.
	ManagedShippingConnections string `envconfig:"MANAGED_SHIPPING_CONNECTIONS" default:""`
	ManagedShippingSSMPrefix   string `envconfig:"MANAGED_SHIPPING_SSM_PREFIX" default:""`
	ShippitSandboxParameters   string `envconfig:"SHIPPIT_SANDBOX_PARAMETERS" default:""`
	ShippitSandboxStage        string `envconfig:"SHIPPIT_SANDBOX_STAGE" default:""`

	AppSecretsSSMPrefix string `envconfig:"APP_SECRETS_SSM_PREFIX" default:""`

	// P18 — shipping carrier credentials for v2 country rollout (IE + NZ via
	// ShipEngine, VN via NinjaVan). Secrets are provisioned in GCP Secret
	// Manager; these fields wire the env-var reads.
	ShipEngineCarrierAccountIE string `envconfig:"SHIPENGINE_CARRIER_ACCOUNT_IE" default:""`
	ShipEngineCarrierAccountNZ string `envconfig:"SHIPENGINE_CARRIER_ACCOUNT_NZ" default:""`
	NinjaVanVNAPIKey           string `envconfig:"NINJAVAN_VN_API_KEY" default:""`
	NinjaVanVNClientID         string `envconfig:"NINJAVAN_VN_CLIENT_ID" default:""`
	NinjaVanVNClientSecret     string `envconfig:"NINJAVAN_VN_CLIENT_SECRET" default:""`

	// Per-tenant carrier credential store (Delhivery, Razorpay, TaxJar,
	// future providers). "gcpsm" → one GCP Secret Manager secret per
	// (tenant, domain, provider, field); "inline" → stores envelope-
	// encrypted ciphertext in the DB column (legacy behaviour). Default
	// is "inline" so local dev without GCP creds still boots.
	// Valid values: "inline", "gcpsm", "bao". Anything else is rejected
	// at startup by Validate — a typo here must not silently leave the
	// wrong backend primary (see ErrShippingSecretStoreUnknown).
	ShippingSecretStore string `envconfig:"SHIPPING_SECRET_STORE" default:"inline"`
	// GCPProjectID is the GCP project used by the merchant-push Pub/Sub
	// publisher (see pushevents.NewPublisher in cmd/marketplace-api).
	//
	// It has NOTHING to do with carrier secrets any more: mark8ly#621
	// removed the GCP Secret Manager backend, and Validate no longer
	// requires this for any ShippingSecretStore mode. It is still
	// load-bearing though — push publishing is skipped when it is empty,
	// and that skip only logs, so removing it from a deployment disables
	// merchant push silently rather than failing loudly.
	GCPProjectID string `envconfig:"GCP_PROJECT_ID" default:""`

	// OpenBaoAddr is the OpenBao API address. Required whenever
	// ShippingSecretStore != "inline" — ChainStore routes any bao://
	// reference to OpenBao BY PREFIX regardless of which mode is
	// configured, so a "gcpsm" deployment with already-migrated rows
	// still needs a working address to resolve them. Validate rejects an
	// empty value outside inline mode for exactly this reason (see
	// ErrOpenBaoAddrRequired).
	OpenBaoAddr string `envconfig:"OPENBAO_ADDR" default:"http://openbao-active.openbao.svc.cluster.local:8200"`
	// OpenBaoRole is the Kubernetes auth role the OpenBao client logs in
	// as. Required whenever ShippingSecretStore != "inline", not only in
	// "bao" mode — a bao:// reference is routed to OpenBao by prefix
	// regardless of the configured mode, so rolling a deployment back
	// from "bao" to "gcpsm" still needs a working login role for any row
	// that already migrated, or that rollback silently breaks every
	// migrated tenant's checkout/shipping/webhook reads. Kubernetes auth
	// cannot proceed without it, so Validate rejects an empty value
	// outside inline mode.
	OpenBaoRole string `envconfig:"OPENBAO_ROLE" default:""`
	// OpenBaoKVMount is the KV v2 mount name. carriersecrets.BaoPath
	// currently hardcodes the "kv" mount prefix independently of this
	// setting, so Validate rejects any other value when
	// ShippingSecretStore=bao — a mismatch here must fail at boot, not
	// on the first merchant credential save. Unused otherwise.
	OpenBaoKVMount string `envconfig:"OPENBAO_KV_MOUNT" default:"kv"`

	// BreakGlassIPHMACKey fingerprints caller IPs before they hit the
	// break-glass audit log or the break_glass_lockouts table (§12.4) —
	// raw IPs must never be persisted. Empty is a safe (if weaker)
	// default: breakglass.HMACIPHash still runs with an empty key rather
	// than panicking, so an unset value degrades to a deterministic but
	// guessable hash instead of crash-looping the service. Set via
	// ExternalSecret in production, same pattern as InternalAuthSecret.
	BreakGlassIPHMACKey string `envconfig:"BREAK_GLASS_IP_HMAC_KEY" default:""`
	// BreakGlassSlackWebhookURL posts a #security-alerts notice on every
	// break-glass login attempt (success and failure). Empty leaves
	// Slack unwired — the login/audit/lockout path works exactly the
	// same without it, since breakglass.SlackClient is a best-effort
	// post-use hook (BreakGlassLoginHandler nil-checks it), not a
	// dependency the login itself needs.
	BreakGlassSlackWebhookURL string `envconfig:"BREAK_GLASS_SLACK_WEBHOOK_URL" default:""`

	// AssistedOnboardingSlackWebhookURL posts a notice when a merchant requests onboarding help. Empty disables the notice, not the feature.
	AssistedOnboardingSlackWebhookURL string `envconfig:"ASSISTED_ONBOARDING_SLACK_WEBHOOK_URL" default:""`

	// AI setup reads seller files through the Tesserix agent gateway. The client
	// secret is linked from AWS Secrets Manager at deploy (locally: a git-ignored env file).
	AISetupEnabled           bool   `envconfig:"AI_SETUP_ENABLED" default:"false"`
	AgentGatewayURL          string `envconfig:"AGENT_GATEWAY_URL" default:"https://agentgateway.tesserix.app"`
	AgentGatewayTokenURL     string `envconfig:"AGENT_GATEWAY_TOKEN_URL" default:"https://tesserix-platform-agents.auth.ap-south-1.amazoncognito.com/oauth2/token"`
	AgentGatewayModel        string `envconfig:"AGENT_GATEWAY_MODEL" default:"vertex-chat"`
	AgentGatewayClientID     string `envconfig:"AGENT_GATEWAY_CLIENT_ID" default:""`
	AgentGatewayClientSecret string `envconfig:"AGENT_GATEWAY_CLIENT_SECRET" default:""`
	// Secrets Manager JSON {client_id, client_secret}; deployed stages set this instead of the two above.
	AgentGatewayClient string `envconfig:"AGENT_GATEWAY_CLIENT" default:""`
	// Deployed stages queue AI setup stages here; empty runs them in process (local only).
	AISetupQueueURL string `envconfig:"AI_SETUP_QUEUE_URL" default:""`
	// The worker Lambda: runs queued stages from POST /events. Only it holds the gateway client.
	AISetupWorker bool `envconfig:"AI_SETUP_WORKER" default:"false"`

	// Zitadel bearer verifier for mobile admin routes (#524 phase 4).
	// Mirrors auth-bff's ZITADEL_ENABLED shape: an explicit boolean,
	// defaulting to false. Since #786 removed the GIP verifier it is a
	// kill switch, not a chooser: false leaves the mobile admin group
	// unmounted entirely, because there is no second issuer left to serve
	// it. When enabled, ValidateZitadel requires both ZitadelIssuer and
	// ZitadelAdminProjectID — see that method's doc comment for why both
	// are mandatory rather than defaulted.
	ZitadelEnabled bool `envconfig:"ZITADEL_ENABLED" default:"false"`
	// ZitadelIssuer is the Zitadel instance's OIDC issuer, used to
	// discover its JWKS for bearer-token verification. All mark8ly
	// projects share one instance (https://auth.tesserix.app).
	ZitadelIssuer string `envconfig:"ZITADEL_ISSUER" default:""`
	// ZitadelAdminProjectID is the mark8ly-admin Zitadel project id, used
	// as the required audience so a mark8ly-storefront token (same
	// issuer, same signer, same human) cannot be replayed as an admin
	// credential. Already deployed on other services as
	// "389070376568619523".
	ZitadelAdminProjectID string `envconfig:"ZITADEL_ADMIN_PROJECT_ID" default:""`

	// --- Merchant device push (mobile-admin) ---
	// PushEventsTopic is the Pub/Sub topic merchant notifications are
	// published to; a push subscription delivers them to the OIDC-gated
	// /pubsub/merchant-push endpoint, which fans out to the store's admin
	// devices via the Expo Push API. Empty disables publishing (the
	// notification stays in-app only).
	PushEventsTopic string `envconfig:"MARKETPLACE_PUSH_TOPIC" default:""`
	// PushOIDCAudience is the audience claim the push subscription stamps
	// on its OIDC token (typically the public endpoint URL). The handler
	// rejects any token whose aud differs. Empty disables verification —
	// only acceptable for local/dev, never prod.
	PushOIDCAudience string `envconfig:"PUSH_OIDC_AUDIENCE" default:""`
	// PushOIDCServiceAccount is the service-account email the push
	// subscription authenticates as. The handler rejects tokens whose
	// email claim differs, so only our subscription can invoke the
	// endpoint. Empty disables the email check.
	PushOIDCServiceAccount string `envconfig:"PUSH_OIDC_SERVICE_ACCOUNT" default:""`

	// --- Seller sign-in (internal/auth: the auth-bff port, Cognito-backed) ---
	// AuthRoutesEnabled mounts /auth/*, /api/v1/{sessions,mfa} and the
	// auth-bff /internal user routes on the admin engine. Off by default so
	// GKE, which still runs auth-bff, is unchanged. ValidateAuthRoutes lists
	// what turning it on requires.
	AuthRoutesEnabled bool `envconfig:"AUTH_ROUTES_ENABLED" default:"false"`
	// IdentityProvider is zitadel (GKE) or cognito (AWS). Under cognito the
	// mobile sign-in routes answer 503 and per-tenant SSO stays unmounted.
	IdentityProvider string `envconfig:"IDENTITY_PROVIDER" default:"zitadel"`
	// Session cookie, the same format and settings auth-bff reads.
	// SessionEncryptKey is the raw AES key (16, 24 or 32 bytes); it also
	// encrypts TOTP secrets and signs admin handoff codes.
	SessionCookieName   string `envconfig:"SESSION_COOKIE_NAME" default:"m8_session"`
	SessionCookieDomain string `envconfig:"SESSION_COOKIE_DOMAIN" default:".mark8ly.local"`
	SessionEncryptKey   string `envconfig:"SESSION_ENCRYPT_KEY" default:""`
	// EmailOTPPepper keys the stored hash of each emailed sign-in code (at
	// least 16 bytes). Empty disables the new-device email step-up.
	EmailOTPPepper string `envconfig:"EMAIL_OTP_PEPPER" default:""`
	// DemoLoginEmails: exact addresses, comma-separated, that skip the
	// new-device email step-up (the shared demo store account).
	DemoLoginEmails          string `envconfig:"DEMO_LOGIN_EMAILS" default:""`
	NotificationSupportEmail string `envconfig:"NOTIFICATION_SUPPORT_EMAIL" default:"help@mark8ly.com"`
	NotificationSecurityURL  string `envconfig:"NOTIFICATION_SECURITY_URL" default:"https://admin.mark8ly.com/settings/security"`
	// The Cognito seller pool POST /auth/login checks passwords against;
	// the same values the platform half reads.
	CognitoSellerPoolID   string `envconfig:"COGNITO_SELLER_POOL_ID" default:""`
	CognitoSellerClientID string `envconfig:"COGNITO_SELLER_CLIENT_ID" default:""`
	// The Cognito shoppers pool behind the storefront engine's
	// /auth/customer/* (mounted when AUTH_ROUTES_ENABLED and
	// IDENTITY_PROVIDER=cognito).
	CognitoShopperPoolID   string `envconfig:"COGNITO_SHOPPER_POOL_ID" default:""`
	CognitoShopperClientID string `envconfig:"COGNITO_SHOPPER_CLIENT_ID" default:""`
	// Google sign-in on the Cognito stack (internal/auth/google): on when
	// GOOGLE_CLIENT_ID is set, which then requires the secret and the
	// redirect URL (the admin app's https://admin.<base>/auth/google/callback).
	GoogleClientID     string `envconfig:"GOOGLE_CLIENT_ID" default:""`
	GoogleClientSecret string `envconfig:"GOOGLE_CLIENT_SECRET" default:""`
	GoogleRedirectURL  string `envconfig:"GOOGLE_REDIRECT_URL" default:""`
	// Native sign-in in the merchant app (internal/auth/mobileauth). These
	// are public OAuth client ids and bundle ids, not credentials: the
	// audiences a phone's Google or Apple identity token may carry. Google
	// is off while MOBILE_GOOGLE_CLIENT_IDS is empty.
	MobileGoogleClientIDs []string `envconfig:"MOBILE_GOOGLE_CLIENT_IDS" default:""`
	MobileAppleBundleIDs  []string `envconfig:"MOBILE_APPLE_BUNDLE_IDS" default:"com.mark8ly.admin"`
	// Passkey sign-in (internal/auth/passkey): the WebAuthn relying party ID
	// (the stage's base domain, e.g. mark8ly.com); empty turns passkeys off.
	// The Android list holds the app's signing-cert SHA-256 fingerprints in
	// hex, colon-separated as `eas credentials` prints them.
	WebAuthnRPID              string   `envconfig:"WEBAUTHN_RP_ID" default:""`
	WebAuthnAndroidCertSHA256 []string `envconfig:"WEBAUTHN_ANDROID_CERT_SHA256" default:""`
}

// Fail-closed boot errors. Each names a setting whose empty value disables a
// control rather than breaking a feature, so an unset var must stop the boot.
var (
	ErrInternalAuthSecretRequired = errors.New(
		"marketplace config: MARKETPLACE_INTERNAL_AUTH_SECRET must be set when ENV != \"dev\" (HeaderTrustAuth gates the whole admin surface)")
	ErrCustomerSessionSecretRequired = errors.New(
		"marketplace config: CUSTOMER_SESSION_SECRET must be set when ENV != \"dev\" (HMAC key for storefront customer sessions)")
	ErrEncryptionModeRequired = errors.New(
		"marketplace config: ENCRYPTION_MODE must be \"aes\" when ENV != \"dev\" (noop stores merchant provider secrets as base64)")
	ErrEncryptionKeyRequired = errors.New(
		"marketplace config: ENCRYPTION_KEY must be set when ENCRYPTION_MODE=aes")
	ErrAuditIngestSecretRequired = errors.New(
		"marketplace config: AUDIT_INGEST_SECRET must be set when ENV != \"dev\" and MODE serves admin routes (it gates /internal audit ingest and the tenant purge)")
	ErrStripeBillingModeMismatch = errors.New(
		"marketplace config: STRIPE_BILLING_SECRET_KEY's mode (test/live) must match CONSOLE_CATALOG_MODE when CONSOLE_CATALOG_URL is set (a mismatch fails only when a merchant pays)")
	ErrStorefrontKeyRequired = errors.New(
		"marketplace config: MARKETPLACE_STOREFRONT_KEY must be set when ENV != \"dev\" and MODE serves storefront routes (RequireStorefrontKey gates the whole /storefront/stores/* surface)")

	// ErrShippingSecretStoreUnknown guards against a typo silently
	// leaving the wrong carrier-secret backend primary — checked in
	// every environment, not just non-dev, since a bad value is a
	// mistake regardless of ENV.
	ErrShippingSecretStoreUnknown = errors.New(
		"marketplace config: SHIPPING_SECRET_STORE must be \"inline\", \"gcpsm\", or \"bao\"")
	// ErrOpenBaoRoleRequired fires when ShippingSecretStore is anything
	// other than "inline" but OPENBAO_ROLE is unset. This is required in
	// "gcpsm" mode too, not only "bao" — ChainStore routes a bao://
	// reference to OpenBao by prefix regardless of which mode is
	// configured, so a deployment rolled back from "bao" to "gcpsm" still
	// needs a working role for any row that already migrated. Without
	// it, the Kubernetes auth login has no role to present and cannot
	// succeed.
	ErrOpenBaoRoleRequired = errors.New(
		"marketplace config: OPENBAO_ROLE must be set when SHIPPING_SECRET_STORE is not \"inline\" (ChainStore routes bao:// references to OpenBao by prefix regardless of mode, so a gcpsm rollback still needs a working role)")
	// ErrOpenBaoAddrRequired fires when ShippingSecretStore is anything
	// other than "inline" but OPENBAO_ADDR is empty, for the same
	// rollback-safety reason as ErrOpenBaoRoleRequired.
	ErrOpenBaoAddrRequired = errors.New(
		"marketplace config: OPENBAO_ADDR must be set when SHIPPING_SECRET_STORE is not \"inline\" (ChainStore routes bao:// references to OpenBao by prefix regardless of mode, so a gcpsm rollback still needs a working address)")
	// ErrOpenBaoKVMountUnsupported fires when ShippingSecretStore=bao
	// and OPENBAO_KV_MOUNT is anything other than "kv". This is a
	// carry-forward from an earlier task: carriersecrets.BaoPath
	// hardcodes the "kv/" logical path prefix independently of whatever
	// mount the OpenBao client is configured with, so a mismatch here
	// can no longer be expressed inside carriersecrets — every read and
	// write would fail at runtime with a "does not start with mount"
	// error on the first merchant credential save instead of at boot.
	ErrOpenBaoKVMountUnsupported = errors.New(
		"marketplace config: OPENBAO_KV_MOUNT must be \"kv\" when SHIPPING_SECRET_STORE=bao (carriersecrets.BaoPath currently assumes the \"kv\" mount)")

	// ErrZitadelIssuerRequired and ErrZitadelAdminProjectIDRequired fire
	// when ZITADEL_ENABLED=true but either value needed to construct
	// auth.NewZitadelVerifier is missing. Checked unconditionally
	// (including ENV=dev) so a misconfigured flag fails loudly at boot
	// rather than reaching main's verifier-selection code disabled or,
	// worse, half-mounted.
	ErrZitadelIssuerRequired = errors.New(
		"marketplace config: ZITADEL_ISSUER must be set when ZITADEL_ENABLED=true")
	ErrZitadelAdminProjectIDRequired = errors.New(
		"marketplace config: ZITADEL_ADMIN_PROJECT_ID must be set when ZITADEL_ENABLED=true (required as the token audience — see auth.NewZitadelVerifier)")

	// ErrAuthRoutesMisconfigured: AUTH_ROUTES_ENABLED without a value sign-in
	// cannot run safely without. Wrapped errors name the variable, never its value.
	ErrAuthRoutesMisconfigured = errors.New("marketplace config: AUTH_ROUTES_ENABLED is misconfigured")

	ErrAuthzBackendUnknown = errors.New(
		"marketplace config: AUTHZ_BACKEND must be \"fga\" or \"postgres\"")
	ErrFGAAPIURLRequired = errors.New(
		"marketplace config: MARKETPLACE_FGA_API_URL must be set when AUTHZ_BACKEND=fga")
)

// Load reads .env (if present) and binds environment variables into Config.
func Load() (*Config, error) {
	_ = godotenv.Load() // .env is optional
	if err := loadSSMEnv(); err != nil {
		return nil, err
	}

	var cfg Config
	if err := envconfig.Process("", &cfg); err != nil {
		return nil, err
	}
	// Deployed stages switch AI setup on by giving it a queue (MarketplaceAdmin's env is near 4 KB).
	if cfg.AISetupQueueURL != "" {
		cfg.AISetupEnabled = true
	}

	// Trim whitespace on internal-auth shared secrets. GCP Secret Manager
	// values pushed via `echo "..." | gcloud secrets ...` carry a trailing
	// LF; ESO mounts the raw bytes verbatim, and the SHA-256 comparison in
	// the X-Internal-Auth middleware fails against trimmed values on the
	// receiving side (platform-api fixed this in commit e43b57a). The
	// 2026-05-05 bondi storefront incident (~25h of /api/v1/storefront/
	// stores/:slug/* 404s) was caused by exactly this trailing LF on
	// MARKETPLACE_PLATFORM_API_SECRET. Trimming here makes the binary
	// robust to future GCP-SM trailing-LF cases without requiring SM-side
	// cleanups.
	// Trimmed BY REFLECTION over every string field whose name ends in
	// Secret, Key, Token or Password, rather than by a hand-kept list.
	//
	// The list was the bug. It named eleven fields and the struct held
	// twenty-one, and the ten it missed included StripeBillingSecretKey —
	// which arrives from GCP SM with a trailing LF and goes straight into
	// an Authorization header. Every Stripe API call in production failed:
	//
	//   Post "https://api.stripe.com/v1/billing_portal/sessions":
	//   net/http: invalid header field value for "Authorization"
	//
	// which surfaced as "Add a card" doing nothing, "Add payment method"
	// returning a 500, and no store ever acquiring a stripe_customer_id.
	// The comment this replaces predicted that failure in those words, for
	// SendGrid and Resend, while the Stripe key twenty-five lines above it
	// in the same struct went unlisted. The 2026-05-05 bondi incident
	// (~25h of storefront 404s) was the same class on
	// MARKETPLACE_PLATFORM_API_SECRET.
	//
	// A rule that covers the whole shape cannot be forgotten by the next
	// person to add a secret, which is the only property that actually
	// prevents a third occurrence.
	trimSecretFields(&cfg)
	cfg.EncryptionMode = strings.ToLower(strings.TrimSpace(cfg.EncryptionMode))
	// Same trailing-LF risk as the secrets above, for the same GCP Secret
	// Manager reason: ZitadelIssuer feeds OIDC discovery (a padded issuer
	// URL fails discovery, disabling mobile admin routes with only a log
	// line) and ZitadelAdminProjectID is compared against the token's
	// "aud" claim (a padded value 401s every otherwise-valid token).
	// ValidateZitadel used to TrimSpace only to test emptiness and then
	// store the raw, untrimmed value — trim here instead so every reader
	// of these fields, not just the emptiness check, sees the same
	// cleaned value.
	cfg.ZitadelIssuer = strings.TrimSpace(cfg.ZitadelIssuer)
	cfg.ZitadelAdminProjectID = strings.TrimSpace(cfg.ZitadelAdminProjectID)
	// Not caught by trimSecretFields' name suffixes.
	cfg.EmailOTPPepper = strings.TrimSpace(cfg.EmailOTPPepper)
	cfg.CognitoSellerPoolID = strings.TrimSpace(cfg.CognitoSellerPoolID)
	cfg.CognitoSellerClientID = strings.TrimSpace(cfg.CognitoSellerClientID)
	cfg.CognitoShopperPoolID = strings.TrimSpace(cfg.CognitoShopperPoolID)
	cfg.CognitoShopperClientID = strings.TrimSpace(cfg.CognitoShopperClientID)
	cfg.GoogleClientID = strings.TrimSpace(cfg.GoogleClientID)
	cfg.GoogleClientSecret = strings.TrimSpace(cfg.GoogleClientSecret)
	cfg.GoogleRedirectURL = strings.TrimSpace(cfg.GoogleRedirectURL)
	cfg.MobileGoogleClientIDs = trimList(cfg.MobileGoogleClientIDs)
	cfg.MobileAppleBundleIDs = trimList(cfg.MobileAppleBundleIDs)
	cfg.WebAuthnRPID = strings.TrimSpace(cfg.WebAuthnRPID)
	cfg.WebAuthnAndroidCertSHA256 = trimList(cfg.WebAuthnAndroidCertSHA256)

	// Here rather than in Validate, where envconfig's required tag enforced the URL before
	// AUTHZ_BACKEND existed: Validate also runs on hand-built Configs that never set it.
	switch cfg.AuthzBackend {
	case "fga":
		if cfg.FGAAPIURL == "" {
			return nil, ErrFGAAPIURLRequired
		}
	case "postgres":
	default:
		return nil, ErrAuthzBackendUnknown
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// Validate refuses to boot outside dev when a security-critical setting is
// missing. Every one of these silently degrades to "no protection" when
// empty, so an unset env var would ship an open service rather than a
// broken one — the failure mode we can least afford to discover in prod.
func (c *Config) Validate() error {
	if err := c.validateMediaStore(); err != nil {
		return err
	}
	// Checked in every environment, including dev — a SHIPPING_SECRET_STORE
	// typo (or selecting bao without the settings it needs) is a
	// misconfiguration, not a security posture that dev gets to relax.
	if err := c.validateShippingSecretStore(); err != nil {
		return err
	}
	// Checked in every environment, including dev, for the same reason
	// as validateShippingSecretStore: a ZITADEL_ENABLED flag with a
	// missing issuer or audience is a misconfiguration, not a security
	// posture dev gets to relax, and must fail the boot rather than
	// leave main() to silently disable or half-mount mobile admin routes.
	if err := c.ValidateZitadel(); err != nil {
		return err
	}
	// Every environment: a sign-in surface missing its key or its secret
	// is a misconfiguration, not a dev relaxation.
	if err := c.ValidateAuthRoutes(); err != nil {
		return err
	}
	if err := c.ValidateStripeBillingMode(); err != nil {
		return err
	}
	if c.Env == "dev" {
		return nil
	}
	if c.InternalAuthSecret == "" {
		return ErrInternalAuthSecretRequired
	}
	if c.CustomerSessionSecret == "" {
		return ErrCustomerSessionSecretRequired
	}
	if c.EncryptionMode != "aes" {
		return ErrEncryptionModeRequired
	}
	if c.EncryptionKey == "" {
		return ErrEncryptionKeyRequired
	}
	// Gated on the mode, not required outright: MODE=admin deliberately does
	// not carry this secret, and demanding it there would crash-loop the
	// admin deployment on the first boot after this check landed.
	//
	// This check is the one that was missing. The storefront gate was
	// no-opped in PRODUCTION for months because the chart injected the
	// secret as STOREFRONT_KEY while this package reads
	// MARKETPLACE_STOREFRONT_KEY (tesserix-k8s#1079). envconfig found
	// nothing, cfg.StorefrontKey stayed "", RequireStorefrontKey took its
	// empty-secret branch, and every /storefront/stores/* route answered 200
	// to a request carrying no key or a wrong one. Nothing upstream could
	// catch that: the Secret existed, synced, and held the right 44 bytes,
	// and the Next.js app sent the header faithfully the whole time. Only
	// the server never read it. A boot that refuses to start turns that
	// class of mistake into a crash-loop on the first deploy.
	if parsedMode, err := mode.Parse(c.Mode); err == nil && parsedMode.RunsStorefront() && c.StorefrontKey == "" {
		return ErrStorefrontKeyRequired
	}
	// The admin engine mounts audit ingest and the tenant purge on this secret, and their
	// middleware passes everything when it is empty.
	if parsedMode, err := mode.Parse(c.Mode); err == nil && parsedMode.RunsAdmin() && c.AuditIngestSecret == "" {
		return ErrAuditIngestSecretRequired
	}
	return nil
}

// validateShippingSecretStore rejects an unrecognised SHIPPING_SECRET_STORE
// value outright (rather than silently coercing it to the "inline"
// default) and checks the settings that a non-"inline" mode depends on but
// does not itself have a working fallback for.
//
// An explicitly-empty SHIPPING_SECRET_STORE is treated as "inline" rather
// than an unknown value: envconfig's `default` tag only applies when the
// variable is completely UNSET, so a var that is SET to "" would otherwise
// fail this switch and crash-loop the service, even though every chart
// today renders `| default "inline"` and would never produce that shape
// live. It is a startup trap, not a live risk, and it costs nothing to
// close.
func (c *Config) validateShippingSecretStore() error {
	if c.ShippingSecretStore == "" {
		c.ShippingSecretStore = "inline"
	}
	switch c.ShippingSecretStore {
	case "inline", "gcpsm", "bao":
	default:
		return fmt.Errorf("%w (got %q)", ErrShippingSecretStoreUnknown, c.ShippingSecretStore)
	}
	if c.ShippingSecretStore == "inline" {
		return nil
	}
	// OPENBAO_ROLE and OPENBAO_ADDR are required in "gcpsm" mode too, not
	// only "bao" — ChainStore.Get/Destroy route a bao:// reference to
	// OpenBao BY PREFIX unconditionally, regardless of which backend is
	// configured as primary. A deployment rolled back from "bao" to
	// "gcpsm" after any row has migrated still needs a working OpenBao
	// login to read it; without these settings that rollback breaks
	// checkout, shipping rates and payment webhooks for every migrated
	// tenant instead of restoring service.
	if c.OpenBaoRole == "" {
		return ErrOpenBaoRoleRequired
	}
	if c.OpenBaoAddr == "" {
		return ErrOpenBaoAddrRequired
	}
	if c.ShippingSecretStore != "bao" {
		return nil
	}
	if c.OpenBaoKVMount != "kv" {
		return fmt.Errorf("%w (got OPENBAO_KV_MOUNT=%q)", ErrOpenBaoKVMountUnsupported, c.OpenBaoKVMount)
	}
	return nil
}

// ValidateZitadel rejects a ZITADEL_ENABLED=true configuration that is
// missing either value auth.NewZitadelVerifier requires. It is a no-op
// when the flag is unset (Zitadel opt-in leaves everything else
// untouched), mirroring auth-bff's ZITADEL_ENABLED/ValidateZitadel shape
// so the two services fail the same way on the same mistake.
//
// Both fields are mandatory, not defaulted: the issuer is needed to
// discover the JWKS at all, and the audience is the one field that
// distinguishes a mark8ly-admin token from a mark8ly-storefront token
// minted by the same shared Zitadel instance for the same human — see
// internal/auth/zitadel_verifier.go's doc comment for the escalation this
// prevents. Defaulting either would make an opt-in feature quietly a
// security hole instead of a startup failure.
// validateMediaStore rejects an unknown store and an S3 store missing either
// bucket, which would otherwise fall back to the fake uploader. "" is the
// zero value tests build Config with, and means gcs like the default.
func (c *Config) validateMediaStore() error {
	switch c.MediaStore {
	case "", "gcs":
		return nil
	case "s3":
		if c.S3Bucket == "" || c.PrivateS3Bucket == "" {
			return fmt.Errorf("config: MARKETPLACE_MEDIA_STORE=s3 needs MARKETPLACE_S3_BUCKET and MARKETPLACE_PRIVATE_S3_BUCKET")
		}
		return nil
	default:
		return fmt.Errorf("config: MARKETPLACE_MEDIA_STORE must be gcs or s3, got %q", c.MediaStore)
	}
}

func (c *Config) ValidateZitadel() error {
	if !c.ZitadelEnabled {
		return nil
	}
	// Both fields are already trimmed in Load — this checks the same
	// value every other reader of c.ZitadelIssuer / c.ZitadelAdminProjectID
	// sees, not a separately-trimmed copy that then lets the untrimmed
	// (possibly newline-padded) original through.
	if c.ZitadelIssuer == "" {
		return ErrZitadelIssuerRequired
	}
	if c.ZitadelAdminProjectID == "" {
		return ErrZitadelAdminProjectIDRequired
	}
	return nil
}

// ValidateAuthRoutes reports whether the sign-in routes may be mounted.
// MARKETPLACE_INTERNAL_AUTH_SECRET is required because POST /auth/login
// answers whether a password is right: without the gate it is an
// unauthenticated credential oracle.
func (c *Config) ValidateAuthRoutes() error {
	if !c.AuthRoutesEnabled {
		return nil
	}
	var missing []string
	if l := len(c.SessionEncryptKey); l != 16 && l != 24 && l != 32 {
		missing = append(missing, "SESSION_ENCRYPT_KEY (16, 24 or 32 bytes)")
	}
	if c.CognitoSellerPoolID == "" {
		missing = append(missing, "COGNITO_SELLER_POOL_ID")
	}
	if c.CognitoSellerClientID == "" {
		missing = append(missing, "COGNITO_SELLER_CLIENT_ID")
	}
	if c.InternalAuthSecret == "" {
		missing = append(missing, "MARKETPLACE_INTERNAL_AUTH_SECRET")
	}
	if c.IdentityProvider == "cognito" && c.CognitoShopperPoolID == "" {
		missing = append(missing, "COGNITO_SHOPPER_POOL_ID")
	}
	if c.IdentityProvider == "cognito" && c.CognitoShopperClientID == "" {
		missing = append(missing, "COGNITO_SHOPPER_CLIENT_ID")
	}
	if c.GoogleClientID != "" && c.GoogleClientSecret == "" {
		missing = append(missing, "GOOGLE_CLIENT_SECRET")
	}
	if c.GoogleClientID != "" && c.GoogleRedirectURL == "" {
		missing = append(missing, "GOOGLE_REDIRECT_URL")
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("%w: needs %s", ErrAuthRoutesMisconfigured, strings.Join(missing, ", "))
}

// CarrierSecretJobConfig is the narrow config surface for a background
// job that only needs to build a per-tenant carrier secret Store (see
// internal/carriersecrets.Build) and talk to Postgres — e.g.
// cmd/refund-sweep-cron — as opposed to the full Config a Gin-serving
// process like cmd/marketplace-api needs.
type CarrierSecretJobConfig struct {
	DatabaseURL         string
	ShippingSecretStore string
	OpenBaoAddr         string
	OpenBaoRole         string
	OpenBaoKVMount      string
	// EncryptionMode/EncryptionKey stay in scope even though this is a
	// "secret store" loader, not a full auth surface: the store needs an
	// Encryptor for "inline" mode and for decoding legacy inline
	// (noop:/aes:) references under any mode.
	EncryptionMode string
	EncryptionKey  string
}

// carrierSecretJobEnv is the envconfig-tagged struct LoadCarrierSecretJob
// binds env vars into. Kept separate from Config so envconfig's
// required-field enforcement only applies to DATABASE_URL, not to
// Config's MARKETPLACE_FGA_API_URL (required for AUTHZ_BACKEND=fga) or its
// prod-only auth secrets (see Validate) — none of which a carrier-secret
// job has any use for.
type carrierSecretJobEnv struct {
	DatabaseURL         string `envconfig:"DATABASE_URL" required:"true"`
	ShippingSecretStore string `envconfig:"SHIPPING_SECRET_STORE" default:"inline"`
	OpenBaoAddr         string `envconfig:"OPENBAO_ADDR" default:"http://openbao-active.openbao.svc.cluster.local:8200"`
	OpenBaoRole         string `envconfig:"OPENBAO_ROLE" default:""`
	OpenBaoKVMount      string `envconfig:"OPENBAO_KV_MOUNT" default:"kv"`
	EncryptionMode      string `envconfig:"ENCRYPTION_MODE" default:""`
	EncryptionKey       string `envconfig:"ENCRYPTION_KEY" default:""`
}

// LoadCarrierSecretJob reads .env (if present) and binds only the env
// vars a carrier-secret-consuming background job needs: DATABASE_URL,
// SHIPPING_SECRET_STORE, GCP_PROJECT_ID, SECRET_NAME_PREFIX, OPENBAO_ADDR,
// OPENBAO_ROLE, OPENBAO_KV_MOUNT, ENCRYPTION_MODE, ENCRYPTION_KEY.
//
// It deliberately does NOT call Load(): Load's envconfig.Process(Config{})
// requires MARKETPLACE_FGA_API_URL under the default AUTHZ_BACKEND=fga and, outside
// ENV=dev, MARKETPLACE_INTERNAL_AUTH_SECRET / CUSTOMER_SESSION_SECRET /
// ENCRYPTION_MODE=aes+ENCRYPTION_KEY (see Validate) — none of which a job
// that only builds a carrier secret Store and talks to Postgres has any
// use for. Loading the full Config here would force such a job to boot
// with settings it never reads, and would widen the blast radius of
// secrets (the customer session secret, the internal auth secret) it
// never touches.
//
// It DOES reuse Config.validateShippingSecretStore() — the one piece of
// validation that must never drift between the API and any other caller
// of internal/carriersecrets.Build — by copying the relevant fields onto
// a throwaway *Config and invoking that same method, rather than
// duplicating its logic here.
func LoadCarrierSecretJob() (*CarrierSecretJobConfig, error) {
	_ = godotenv.Load() // .env is optional

	var env carrierSecretJobEnv
	if err := envconfig.Process("", &env); err != nil {
		return nil, err
	}

	// validateShippingSecretStore is a method on *Config and also
	// normalises ShippingSecretStore ("" -> "inline") in place — run it
	// through a throwaway Config carrying only the fields it reads, then
	// copy the (possibly normalised) value back out.
	validation := &Config{
		ShippingSecretStore: env.ShippingSecretStore,
		OpenBaoAddr:         env.OpenBaoAddr,
		OpenBaoRole:         env.OpenBaoRole,
		OpenBaoKVMount:      env.OpenBaoKVMount,
	}
	if err := validation.validateShippingSecretStore(); err != nil {
		return nil, err
	}

	return &CarrierSecretJobConfig{
		DatabaseURL:         env.DatabaseURL,
		ShippingSecretStore: validation.ShippingSecretStore,
		OpenBaoAddr:         env.OpenBaoAddr,
		OpenBaoRole:         env.OpenBaoRole,
		OpenBaoKVMount:      env.OpenBaoKVMount,
		EncryptionMode:      strings.ToLower(strings.TrimSpace(env.EncryptionMode)),
		EncryptionKey:       strings.TrimSpace(env.EncryptionKey),
	}, nil
}

// secretFieldSuffixes names the shapes that carry credentials. A field whose
// name ends in one of these has its value trimmed by trimSecretFields.
//
// Suffix matching, not an allowlist of names, deliberately: the failure mode
// being prevented is somebody adding a secret and not knowing there is a list
// to add it to.
var secretFieldSuffixes = []string{"Secret", "Key", "Token", "Password"}

// isSecretFieldName reports whether a struct field name looks like a
// credential.
func isSecretFieldName(name string) bool {
	for _, suffix := range secretFieldSuffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// trimSecretFields strips leading and trailing whitespace from every settable
// string field on cfg whose name looks like a credential.
//
// Whitespace is never meaningful in a credential, and GCP Secret Manager
// routinely hands back a trailing LF — a file written with a final newline is
// the normal case, not an error. Trimming at the boundary means no consumer
// has to remember.
func trimSecretFields(cfg *Config) {
	value := reflect.ValueOf(cfg).Elem()
	structType := value.Type()
	for i := 0; i < structType.NumField(); i++ {
		field := value.Field(i)
		if field.Kind() != reflect.String || !field.CanSet() {
			continue
		}
		if !isSecretFieldName(structType.Field(i).Name) {
			continue
		}
		field.SetString(strings.TrimSpace(field.String()))
	}
}

// trimList trims each entry and drops empty ones, so an unset or
// comma-padded list variable reads as the ids it actually names.
func trimList(in []string) []string {
	out := in[:0]
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// StripeConnectEnabled reports whether sellers can connect Stripe by OAuth.
func (c Config) StripeConnectEnabled() bool {
	return c.StripeConnectSecretKey != "" && c.StripeConnectClientID != "" && c.StripeConnectWebhookSecret != ""
}

// SquareConnectEnabled reports whether sellers can connect Square by OAuth.
func (c Config) SquareConnectEnabled() bool {
	return c.SquareAppID != "" && c.SquareAppSecret != "" && c.SquareWebhookSignatureKey != ""
}

// SquareWebhookURL is the notification URL registered in the Square app; Square
// signs it with each event, so it must match exactly.
func (c Config) SquareWebhookURL() string {
	return strings.TrimRight(c.PublicAPIBaseURL, "/") + "/api/v1/connect-webhooks/square"
}

// ValidateStripeBillingMode refuses a billing key whose Stripe mode differs
// from the console catalog's. Checked only when both are configured; without
// a catalog URL, prices come from the compiled catalog.
func (c *Config) ValidateStripeBillingMode() error {
	if c.StripeBillingSecretKey == "" || c.ConsoleCatalogURL == "" {
		return nil
	}
	var keyMode string
	switch {
	case strings.HasPrefix(c.StripeBillingSecretKey, "sk_live_"), strings.HasPrefix(c.StripeBillingSecretKey, "rk_live_"):
		keyMode = "live"
	case strings.HasPrefix(c.StripeBillingSecretKey, "sk_test_"), strings.HasPrefix(c.StripeBillingSecretKey, "rk_test_"):
		keyMode = "test"
	}
	if keyMode == "" || keyMode != c.ConsoleCatalogMode {
		return ErrStripeBillingModeMismatch
	}
	return nil
}
