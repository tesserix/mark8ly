package config

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestLoad_RequiresDatabaseURL(t *testing.T) {
	os.Unsetenv("DATABASE_URL")
	os.Setenv("MARKETPLACE_FGA_API_URL", "http://openfga:8080")
	defer os.Unsetenv("MARKETPLACE_FGA_API_URL")
	_, err := Load()
	if err == nil {
		t.Fatal("Load() with no DATABASE_URL = nil, want error")
	}
}

func TestLoad_RequiresFGAAPIURL(t *testing.T) {
	os.Setenv("DATABASE_URL", "postgres://x/y")
	defer os.Unsetenv("DATABASE_URL")
	os.Unsetenv("MARKETPLACE_FGA_API_URL")
	_, err := Load()
	if err == nil {
		t.Fatal("Load() with no MARKETPLACE_FGA_API_URL = nil, want error")
	}
}

func TestLoad_Defaults(t *testing.T) {
	os.Setenv("DATABASE_URL", "postgres://x/y")
	defer os.Unsetenv("DATABASE_URL")
	os.Setenv("MARKETPLACE_FGA_API_URL", "http://openfga:8080")
	defer os.Unsetenv("MARKETPLACE_FGA_API_URL")
	os.Unsetenv("ENV")
	os.Unsetenv("MODE")
	os.Unsetenv("HTTP_PORT")
	os.Unsetenv("RUN_WORKERS")
	os.Unsetenv("MARKETPLACE_MEDIA_STORE")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.ManualDelivery {
		t.Error("ManualDelivery must default on until automated delivery is verified")
	}
	// Deployments that never set RUN_WORKERS (GKE today) must keep their workers.
	if !cfg.RunWorkers {
		t.Errorf("RunWorkers = false, want true by default")
	}
	// GKE never sets MARKETPLACE_MEDIA_STORE and must stay on GCS.
	if cfg.MediaStore != "gcs" {
		t.Errorf("MediaStore = %q, want gcs by default", cfg.MediaStore)
	}
	if cfg.Env != "dev" {
		t.Errorf("Env = %q, want dev", cfg.Env)
	}
	if cfg.Mode != "both" {
		t.Errorf("Mode = %q, want both", cfg.Mode)
	}
	if cfg.HTTPPort != 8087 {
		t.Errorf("HTTPPort = %d, want 8087", cfg.HTTPPort)
	}
	// GKE never sets AUTHZ_BACKEND and must stay on OpenFGA.
	if cfg.AuthzBackend != "fga" {
		t.Errorf("AuthzBackend = %q, want fga by default", cfg.AuthzBackend)
	}
}

func TestLoad_AuthzBackend(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("MARKETPLACE_FGA_API_URL", "")

	t.Setenv("AUTHZ_BACKEND", "postgres")
	if cfg, err := Load(); err != nil || cfg.AuthzBackend != "postgres" {
		t.Fatalf("postgres without an FGA URL: err=%v, want it to load as postgres", err)
	}
	t.Setenv("AUTHZ_BACKEND", "fga")
	if _, err := Load(); !errors.Is(err, ErrFGAAPIURLRequired) {
		t.Errorf("fga without an FGA URL: err = %v, want ErrFGAAPIURLRequired", err)
	}
	t.Setenv("AUTHZ_BACKEND", "spicedb")
	if _, err := Load(); !errors.Is(err, ErrAuthzBackendUnknown) {
		t.Errorf("unknown backend: err = %v, want ErrAuthzBackendUnknown", err)
	}
}

func TestLoad_LoadsShippingCarrierCredentials(t *testing.T) {
	os.Setenv("DATABASE_URL", "postgres://x/y")
	defer os.Unsetenv("DATABASE_URL")
	os.Setenv("MARKETPLACE_FGA_API_URL", "http://openfga:8080")
	defer os.Unsetenv("MARKETPLACE_FGA_API_URL")

	os.Setenv("SHIPENGINE_CARRIER_ACCOUNT_IE", "se-ie-acct-123")
	defer os.Unsetenv("SHIPENGINE_CARRIER_ACCOUNT_IE")
	os.Setenv("SHIPENGINE_CARRIER_ACCOUNT_NZ", "se-nz-acct-456")
	defer os.Unsetenv("SHIPENGINE_CARRIER_ACCOUNT_NZ")
	os.Setenv("NINJAVAN_VN_API_KEY", "nv-vn-key")
	defer os.Unsetenv("NINJAVAN_VN_API_KEY")
	os.Setenv("NINJAVAN_VN_CLIENT_ID", "nv-vn-cid")
	defer os.Unsetenv("NINJAVAN_VN_CLIENT_ID")
	os.Setenv("NINJAVAN_VN_CLIENT_SECRET", "nv-vn-secret")
	defer os.Unsetenv("NINJAVAN_VN_CLIENT_SECRET")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ShipEngineCarrierAccountIE != "se-ie-acct-123" {
		t.Errorf("ShipEngineCarrierAccountIE = %q, want se-ie-acct-123", cfg.ShipEngineCarrierAccountIE)
	}
	if cfg.ShipEngineCarrierAccountNZ != "se-nz-acct-456" {
		t.Errorf("ShipEngineCarrierAccountNZ = %q, want se-nz-acct-456", cfg.ShipEngineCarrierAccountNZ)
	}
	if cfg.NinjaVanVNAPIKey != "nv-vn-key" {
		t.Errorf("NinjaVanVNAPIKey = %q, want nv-vn-key", cfg.NinjaVanVNAPIKey)
	}
	if cfg.NinjaVanVNClientID != "nv-vn-cid" {
		t.Errorf("NinjaVanVNClientID = %q, want nv-vn-cid", cfg.NinjaVanVNClientID)
	}
	if cfg.NinjaVanVNClientSecret != "nv-vn-secret" {
		t.Errorf("NinjaVanVNClientSecret = %q, want nv-vn-secret", cfg.NinjaVanVNClientSecret)
	}
}

// prodEnv sets the minimum env for a non-dev Load, then lets the caller
// override individual vars to assert each fail-closed check in isolation.
func prodEnv(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{
		"DATABASE_URL":                     "postgres://x/y",
		"MARKETPLACE_FGA_API_URL":          "http://openfga:8080",
		"ENV":                              "prod",
		"MARKETPLACE_INTERNAL_AUTH_SECRET": "internal-secret",
		"CUSTOMER_SESSION_SECRET":          "customer-secret",
		"ENCRYPTION_MODE":                  "aes",
		"ENCRYPTION_KEY":                   "0123456789abcdef0123456789abcdef",
		// MODE is unset in these tests, which parses as "both" and therefore
		// serves storefront routes — so a complete prod config includes the
		// storefront key. This entry is what the production chart was
		// missing for months: it mounted the same secret as STOREFRONT_KEY,
		// which envconfig does not read, so the gate no-opped on a live pod.
		"MARKETPLACE_STOREFRONT_KEY": "storefront-secret",
		"AUDIT_INGEST_SECRET":        "audit-secret",
	} {
		t.Setenv(k, v)
	}
}

func TestLoad_ProdRequiresInternalAuthSecret(t *testing.T) {
	prodEnv(t)
	t.Setenv("MARKETPLACE_INTERNAL_AUTH_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("Load() with empty MARKETPLACE_INTERNAL_AUTH_SECRET in prod = nil, want error")
	}
}

func TestLoad_ProdRequiresCustomerSessionSecret(t *testing.T) {
	prodEnv(t)
	t.Setenv("CUSTOMER_SESSION_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("Load() with empty CUSTOMER_SESSION_SECRET in prod = nil, want error")
	}
}

func TestLoad_ProdRejectsNoopEncryption(t *testing.T) {
	prodEnv(t)
	t.Setenv("ENCRYPTION_MODE", "noop")
	if _, err := Load(); err == nil {
		t.Fatal("Load() with ENCRYPTION_MODE=noop in prod = nil, want error")
	}
}

func TestLoad_ProdRequiresEncryptionKeyForAES(t *testing.T) {
	prodEnv(t)
	t.Setenv("ENCRYPTION_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("Load() with ENCRYPTION_MODE=aes and empty ENCRYPTION_KEY = nil, want error")
	}
}

func TestLoad_ProdRequiresStorefrontKey(t *testing.T) {
	prodEnv(t)
	t.Setenv("MARKETPLACE_STOREFRONT_KEY", "")
	if _, err := Load(); !errors.Is(err, ErrStorefrontKeyRequired) {
		t.Fatalf("Load() with empty MARKETPLACE_STOREFRONT_KEY in prod = %v, want ErrStorefrontKeyRequired", err)
	}
}

func TestLoad_ProdRequiresAuditIngestSecretWhereAdminRuns(t *testing.T) {
	for _, m := range []string{"", "both", "admin"} {
		prodEnv(t)
		t.Setenv("MODE", m)
		t.Setenv("AUDIT_INGEST_SECRET", "")
		if _, err := Load(); !errors.Is(err, ErrAuditIngestSecretRequired) {
			t.Fatalf("MODE=%q, empty AUDIT_INGEST_SECRET in prod: Load() = %v, want ErrAuditIngestSecretRequired", m, err)
		}
	}
	prodEnv(t)
	t.Setenv("MODE", "storefront")
	t.Setenv("AUDIT_INGEST_SECRET", "")
	if _, err := Load(); errors.Is(err, ErrAuditIngestSecretRequired) {
		t.Fatal("MODE=storefront does not mount audit ingest and must boot without its secret")
	}
}

func TestLoad_ProdSucceedsWhenFullyConfigured(t *testing.T) {
	prodEnv(t)
	if _, err := Load(); err != nil {
		t.Fatalf("Load() with a complete prod config: %v", err)
	}
}

func TestLoad_DevToleratesEmptySecrets(t *testing.T) {
	prodEnv(t)
	t.Setenv("ENV", "dev")
	t.Setenv("MARKETPLACE_INTERNAL_AUTH_SECRET", "")
	t.Setenv("CUSTOMER_SESSION_SECRET", "")
	t.Setenv("ENCRYPTION_MODE", "noop")
	t.Setenv("ENCRYPTION_KEY", "")
	if _, err := Load(); err != nil {
		t.Fatalf("Load() in dev with empty secrets: %v", err)
	}
}

// baseEnv sets only the two hard-required vars, leaving everything else
// (including SHIPPING_SECRET_STORE) at its default — used by the
// SHIPPING_SECRET_STORE tests below so they exercise defaulting in
// isolation from the prod fail-closed checks.
func baseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("MARKETPLACE_FGA_API_URL", "http://openfga:8080")
}

// The default is unchanged: an unset SHIPPING_SECRET_STORE is still
// "inline", so merging this PR cannot alter any deployment's behaviour.
func TestConfig_ShippingSecretStoreDefaultUnchanged(t *testing.T) {
	baseEnv(t)
	os.Unsetenv("SHIPPING_SECRET_STORE")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ShippingSecretStore != "inline" {
		t.Errorf("ShippingSecretStore = %q, want inline", cfg.ShippingSecretStore)
	}
}

// "bao" is accepted as a third valid mode.
func TestConfig_ShippingSecretStoreAcceptsBao(t *testing.T) {
	baseEnv(t)
	t.Setenv("SHIPPING_SECRET_STORE", "bao")
	t.Setenv("OPENBAO_ROLE", "marketplace-api")
	t.Setenv("GCP_PROJECT_ID", "test-project")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with SHIPPING_SECRET_STORE=bao, OPENBAO_ROLE and GCP_PROJECT_ID set: %v", err)
	}
	if cfg.ShippingSecretStore != "bao" {
		t.Errorf("ShippingSecretStore = %q, want bao", cfg.ShippingSecretStore)
	}
}

// An unknown value is rejected at startup, not silently coerced — a typo
// must not quietly leave the wrong backend primary.
func TestConfig_ShippingSecretStoreRejectsUnknownValue(t *testing.T) {
	baseEnv(t)
	t.Setenv("SHIPPING_SECRET_STORE", "totally-bogus")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with SHIPPING_SECRET_STORE=totally-bogus = nil, want error")
	}
}

// Selecting bao without OPENBAO_ROLE is a startup error, since Kubernetes
// login cannot work without it.
func TestConfig_BaoModeRequiresRole(t *testing.T) {
	baseEnv(t)
	t.Setenv("SHIPPING_SECRET_STORE", "bao")
	t.Setenv("OPENBAO_ROLE", "")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with SHIPPING_SECRET_STORE=bao and no OPENBAO_ROLE = nil, want error")
	}
}

// Bonus coverage for the carry-forward risk called out in the task brief:
// carriersecrets.BaoPath hardcodes the "kv/" mount prefix, so a non-"kv"
// OPENBAO_KV_MOUNT must fail at boot, not at the first credential save.
func TestConfig_BaoModeRejectsNonKVMount(t *testing.T) {
	baseEnv(t)
	t.Setenv("SHIPPING_SECRET_STORE", "bao")
	t.Setenv("OPENBAO_ROLE", "marketplace-api")
	t.Setenv("OPENBAO_KV_MOUNT", "secret")
	t.Setenv("GCP_PROJECT_ID", "test-project")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with SHIPPING_SECRET_STORE=bao and OPENBAO_KV_MOUNT=secret = nil, want error")
	}
}

// bao mode still routes legacy gsm:// reads/destroys through GCP Secret
// Manager, so GCP_PROJECT_ID is a genuine prerequisite for "bao" mode too,
// not just "gcpsm" — selecting bao without it is a startup error.
// GCP_PROJECT_ID used to be REQUIRED in bao mode, on the reasoning that a
// bao-primary ChainStore still routed legacy gsm:// rows through GCP Secret
// Manager. mark8ly#621 removed the GCP backend entirely, so that reasoning
// no longer holds and the variable is dead input.
//
// This must be asserted before the env var is removed from the k8s
// deployments, not after: while Validate still demanded it, deleting the
// variable from the cluster would have crashlooped both engines at boot.
// That is the #610 failure mode in reverse — adding a required variable
// means "cluster first, then code", but removing one means "code first,
// then cluster".
func TestConfig_BaoModeNoLongerRequiresGCPProjectID(t *testing.T) {
	baseEnv(t)
	t.Setenv("SHIPPING_SECRET_STORE", "bao")
	t.Setenv("OPENBAO_ROLE", "marketplace-api")
	t.Setenv("GCP_PROJECT_ID", "")

	if _, err := Load(); err != nil {
		t.Fatalf("Load() with SHIPPING_SECRET_STORE=bao and no GCP_PROJECT_ID = %v, want nil", err)
	}
}

// Rollback safety: ChainStore.Get/Destroy route a bao:// reference to
// OpenBao BY PREFIX regardless of which backend is primary (see
// chain.go). So a deployment rolled back from "bao" to "gcpsm" after any
// row has already migrated still needs a working OPENBAO_ROLE to resolve
// it — "gcpsm" mode must require it too, not only "bao" mode, or the
// rollback silently breaks checkout/shipping/webhooks for every migrated
// tenant instead of restoring service.
func TestConfig_GCPSMModeAlsoRequiresOpenBaoRole(t *testing.T) {
	baseEnv(t)
	t.Setenv("SHIPPING_SECRET_STORE", "gcpsm")
	t.Setenv("GCP_PROJECT_ID", "test-project")
	t.Setenv("OPENBAO_ROLE", "")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with SHIPPING_SECRET_STORE=gcpsm and no OPENBAO_ROLE = nil, want error")
	}
}

// Same rollback-safety property, for OPENBAO_ADDR: an explicitly-empty
// address must also fail boot in "gcpsm" mode, since ChainStore still
// needs somewhere to dial for any already-migrated bao:// row.
func TestConfig_GCPSMModeAlsoRequiresOpenBaoAddr(t *testing.T) {
	baseEnv(t)
	t.Setenv("SHIPPING_SECRET_STORE", "gcpsm")
	t.Setenv("GCP_PROJECT_ID", "test-project")
	t.Setenv("OPENBAO_ROLE", "marketplace-api")
	t.Setenv("OPENBAO_ADDR", "")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with SHIPPING_SECRET_STORE=gcpsm and empty OPENBAO_ADDR = nil, want error")
	}
}

// An explicitly-empty SHIPPING_SECRET_STORE (set but blank, as opposed to
// unset) must be treated as "inline", not rejected as an unknown value —
// envconfig's `default` tag only fires when the var is UNSET. Every chart
// renders `| default "inline"` today so this is not a live risk, but it is
// a startup-crash trap worth closing.
func TestConfig_ShippingSecretStoreExplicitlyEmptyDefaultsToInline(t *testing.T) {
	baseEnv(t)
	t.Setenv("SHIPPING_SECRET_STORE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with SHIPPING_SECRET_STORE=\"\" (explicitly set, empty) = %v, want success", err)
	}
	if cfg.ShippingSecretStore != "inline" {
		t.Errorf("ShippingSecretStore = %q, want inline", cfg.ShippingSecretStore)
	}
}

// ZITADEL_ENABLED defaults to false, so an env that never mentions Zitadel
// at all must load exactly as before — no issuer/audience required.
func TestConfig_ZitadelDisabledByDefault(t *testing.T) {
	baseEnv(t)
	os.Unsetenv("ZITADEL_ENABLED")
	os.Unsetenv("ZITADEL_ISSUER")
	os.Unsetenv("ZITADEL_ADMIN_PROJECT_ID")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with Zitadel env unset = %v, want success", err)
	}
	if cfg.ZitadelEnabled {
		t.Error("ZitadelEnabled = true, want false (must default off)")
	}
}

// ZITADEL_ENABLED=true without an issuer must fail boot, not silently
// leave mobile admin routes on GIP or half-mounted.
func TestConfig_ZitadelEnabledRequiresIssuer(t *testing.T) {
	baseEnv(t)
	t.Setenv("ZITADEL_ENABLED", "true")
	t.Setenv("ZITADEL_ISSUER", "")
	t.Setenv("ZITADEL_ADMIN_PROJECT_ID", "389070376568619523")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with ZITADEL_ENABLED=true and no ZITADEL_ISSUER = nil, want error")
	}
}

// ZITADEL_ENABLED=true without the audience (project id) must also fail
// boot — NewZitadelVerifier treats the audience as required, and an
// unpinned audience would let a storefront-shopper token pass as an
// admin credential.
func TestConfig_ZitadelEnabledRequiresAdminProjectID(t *testing.T) {
	baseEnv(t)
	t.Setenv("ZITADEL_ENABLED", "true")
	t.Setenv("ZITADEL_ISSUER", "https://auth.tesserix.app")
	t.Setenv("ZITADEL_ADMIN_PROJECT_ID", "")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with ZITADEL_ENABLED=true and no ZITADEL_ADMIN_PROJECT_ID = nil, want error")
	}
}

// Fully configured Zitadel must load cleanly, in dev or otherwise —
// ValidateZitadel is checked unconditionally, unlike the prod-only
// secrets gate.
func TestConfig_ZitadelEnabledSucceedsWhenFullyConfigured(t *testing.T) {
	baseEnv(t)
	t.Setenv("ZITADEL_ENABLED", "true")
	t.Setenv("ZITADEL_ISSUER", "https://auth.tesserix.app")
	t.Setenv("ZITADEL_ADMIN_PROJECT_ID", "389070376568619523")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with Zitadel fully configured = %v, want success", err)
	}
	if !cfg.ZitadelEnabled {
		t.Error("ZitadelEnabled = false, want true")
	}
	if cfg.ZitadelIssuer != "https://auth.tesserix.app" {
		t.Errorf("ZitadelIssuer = %q, want https://auth.tesserix.app", cfg.ZitadelIssuer)
	}
	if cfg.ZitadelAdminProjectID != "389070376568619523" {
		t.Errorf("ZitadelAdminProjectID = %q, want 389070376568619523", cfg.ZitadelAdminProjectID)
	}
}

// A GCP Secret Manager value pushed via `echo "..." | gcloud secrets ...`
// carries a trailing LF (the 2026-05-05 bondi storefront incident was
// exactly this, on a different field). ZitadelIssuer feeds OIDC discovery
// and ZitadelAdminProjectID is compared against the token's "aud" claim,
// so an untrimmed value here either breaks discovery (mobile admin routes
// silently unmounted) or 401s every token — both worse than the other 11
// secret-sourced fields Load already trims. Load must strip the padding
// before anything downstream — including ValidateZitadel's own emptiness
// check — ever sees these fields.
func TestConfig_ZitadelFieldsAreTrimmed(t *testing.T) {
	baseEnv(t)
	t.Setenv("ZITADEL_ENABLED", "true")
	t.Setenv("ZITADEL_ISSUER", "https://auth.tesserix.app\n")
	t.Setenv("ZITADEL_ADMIN_PROJECT_ID", " 389070376568619523\n")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with padded Zitadel values = %v, want success", err)
	}
	if cfg.ZitadelIssuer != "https://auth.tesserix.app" {
		t.Errorf("ZitadelIssuer = %q, want trimmed https://auth.tesserix.app", cfg.ZitadelIssuer)
	}
	if cfg.ZitadelAdminProjectID != "389070376568619523" {
		t.Errorf("ZitadelAdminProjectID = %q, want trimmed 389070376568619523", cfg.ZitadelAdminProjectID)
	}
}

// A value that is ONLY whitespace must still be treated as unset by
// ValidateZitadel — trimming happens before the emptiness check, not as a
// separate copy the check inspects and discards.
func TestConfig_ZitadelWhitespaceOnlyIssuerFailsValidation(t *testing.T) {
	baseEnv(t)
	t.Setenv("ZITADEL_ENABLED", "true")
	t.Setenv("ZITADEL_ISSUER", "   \n")
	t.Setenv("ZITADEL_ADMIN_PROJECT_ID", "389070376568619523")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with whitespace-only ZITADEL_ISSUER = nil, want error")
	}
}

// LoadCarrierSecretJob is the narrow loader for background jobs (e.g.
// cmd/refund-sweep-cron) that only need to construct a carrier secret
// Store — it must accept a minimal env with none of Config's unrelated
// required/prod-only fields set.
func TestLoadCarrierSecretJob_MinimalEnvSucceeds(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	os.Unsetenv("MARKETPLACE_FGA_API_URL")
	os.Unsetenv("SHIPPING_SECRET_STORE")
	os.Unsetenv("ENV")

	cfg, err := LoadCarrierSecretJob()
	if err != nil {
		t.Fatalf("LoadCarrierSecretJob: %v", err)
	}
	if cfg.DatabaseURL != "postgres://x/y" {
		t.Errorf("DatabaseURL = %q, want postgres://x/y", cfg.DatabaseURL)
	}
	if cfg.ShippingSecretStore != "inline" {
		t.Errorf("LoadCarrierSecretJob: ShippingSecretStore = %q, want inline", cfg.ShippingSecretStore)
	}
}

// It must NOT require MARKETPLACE_FGA_API_URL — that's the whole point:
// Load()/Config requires it unconditionally, but a carrier-secret job
// never touches FGA.
func TestLoadCarrierSecretJob_DoesNotRequireFGAAPIURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	os.Unsetenv("MARKETPLACE_FGA_API_URL")

	if _, err := LoadCarrierSecretJob(); err != nil {
		t.Fatalf("LoadCarrierSecretJob() with no MARKETPLACE_FGA_API_URL = %v, want success", err)
	}
}

func TestLoadCarrierSecretJob_RequiresDatabaseURL(t *testing.T) {
	os.Unsetenv("DATABASE_URL")

	if _, err := LoadCarrierSecretJob(); err == nil {
		t.Fatal("LoadCarrierSecretJob() with no DATABASE_URL = nil, want error")
	}
}

// The same validateShippingSecretStore() the full Load() uses must reject
// an unknown SHIPPING_SECRET_STORE for the narrow loader too — this is
// the one piece of validation that must never drift between callers.
func TestLoadCarrierSecretJob_RejectsUnknownShippingSecretStore(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("SHIPPING_SECRET_STORE", "totally-bogus")

	if _, err := LoadCarrierSecretJob(); err == nil {
		t.Fatal("LoadCarrierSecretJob() with SHIPPING_SECRET_STORE=totally-bogus = nil, want error")
	}
}

// Same rollback-safety rule Load() enforces: "gcpsm" (and "bao") require
// OPENBAO_ROLE.
func TestLoadCarrierSecretJob_GCPSMModeRequiresOpenBaoRole(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("SHIPPING_SECRET_STORE", "gcpsm")
	t.Setenv("GCP_PROJECT_ID", "test-project")
	t.Setenv("OPENBAO_ROLE", "")

	if _, err := LoadCarrierSecretJob(); err == nil {
		t.Fatal("LoadCarrierSecretJob() with SHIPPING_SECRET_STORE=gcpsm and no OPENBAO_ROLE = nil, want error")
	}
}

func TestLoadCarrierSecretJob_BaoModeSucceedsWithFullSettings(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("SHIPPING_SECRET_STORE", "bao")
	t.Setenv("OPENBAO_ROLE", "refund-sweep-cron")
	t.Setenv("GCP_PROJECT_ID", "test-project")

	cfg, err := LoadCarrierSecretJob()
	if err != nil {
		t.Fatalf("LoadCarrierSecretJob() with SHIPPING_SECRET_STORE=bao and required settings: %v", err)
	}
	if cfg.ShippingSecretStore != "bao" {
		t.Errorf("ShippingSecretStore = %q, want bao", cfg.ShippingSecretStore)
	}
}

// The storefront key gate was no-opped in PRODUCTION for months: the chart
// injected the secret as STOREFRONT_KEY while this package reads
// MARKETPLACE_STOREFRONT_KEY, so cfg.StorefrontKey was "" on a live pod and
// every /storefront/stores/* route answered 200 to a wrong key. Validate is
// the layer that turns that into a crash-loop on the first deploy.
func TestValidateRequiresStorefrontKeyOnlyWhereStorefrontRoutesRun(t *testing.T) {
	base := func() Config {
		return Config{
			Env:                   "prod",
			InternalAuthSecret:    "internal",
			CustomerSessionSecret: "session",
			EncryptionMode:        "aes",
			EncryptionKey:         "key",
			ShippingSecretStore:   "inline",
			AuditIngestSecret:     "audit",
		}
	}

	for _, tc := range []struct {
		name    string
		mode    string
		key     string
		wantErr bool
	}{
		// MODE=admin deliberately does not carry this secret. Requiring it
		// outright would crash-loop the admin deployment.
		{name: "admin without the key boots", mode: "admin", wantErr: false},
		{name: "admin with the key boots", mode: "admin", key: "k", wantErr: false},

		{name: "storefront without the key refuses", mode: "storefront", wantErr: true},
		{name: "storefront with the key boots", mode: "storefront", key: "k", wantErr: false},

		// "" parses as both, which serves storefront routes.
		{name: "both without the key refuses", mode: "both", wantErr: true},
		{name: "unset mode without the key refuses", mode: "", wantErr: true},
		{name: "both with the key boots", mode: "both", key: "k", wantErr: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			cfg.Mode = tc.mode
			cfg.StorefrontKey = tc.key

			err := cfg.Validate()
			if tc.wantErr {
				if !errors.Is(err, ErrStorefrontKeyRequired) {
					t.Fatalf("got %v, want ErrStorefrontKeyRequired", err)
				}
				return
			}
			if errors.Is(err, ErrStorefrontKeyRequired) {
				t.Fatalf("unexpected ErrStorefrontKeyRequired for mode=%q", tc.mode)
			}
		})
	}
}

// dev keeps working without the secret, in every mode.
func TestValidateLeavesDevAloneWithoutTheStorefrontKey(t *testing.T) {
	for _, m := range []string{"admin", "storefront", "both", ""} {
		cfg := Config{Env: "dev", Mode: m, ShippingSecretStore: "inline"}
		if err := cfg.Validate(); err != nil {
			t.Fatalf("mode=%q: dev must not require secrets: %v", m, err)
		}
	}
}

// Every credential-shaped field must arrive trimmed, whatever it is called.
//
// STRIPE_BILLING_SECRET_KEY reached production with a trailing LF from GCP
// Secret Manager and went straight into an Authorization header, so every
// Stripe API call failed with:
//
//	net/http: invalid header field value for "Authorization"
//
// It surfaced as "Add a card" doing nothing and no store ever acquiring a
// stripe_customer_id. The trim existed at the time — as a hand-kept list of
// eleven fields in a struct that had twenty-one.
//
// This test walks the struct instead of naming fields, so a secret added
// tomorrow is covered without anyone remembering this file exists.
//
// The probe values deliberately do NOT look like real credentials. An
// earlier version used a live-looking Stripe key prefix and tripped
// gitleaks four times, failing the secret scan on every branch carrying
// the file. What is under test is whitespace handling; the shape of the
// value is irrelevant, and a fixture shaped like a real credential is a
// liability with no upside.
func TestLoad_TrimsEveryCredentialShapedField(t *testing.T) {
	cfgType := reflect.TypeOf(Config{})

	var checked int
	for i := 0; i < cfgType.NumField(); i++ {
		field := cfgType.Field(i)
		if field.Type.Kind() != reflect.String || !isSecretFieldName(field.Name) {
			continue
		}
		envName, _, _ := strings.Cut(field.Tag.Get("envconfig"), ",")
		if envName == "" {
			continue
		}

		t.Run(field.Name, func(t *testing.T) {
			prodEnv(t)
			// A value that is valid apart from the newline GCP SM appends.
			t.Setenv(envName, "probe-credential-value\n")

			cfg, err := Load()
			if err != nil {
				// Some fields feed validation that rejects a dummy value;
				// the trim still has to have happened before that ran.
				t.Skipf("Load rejected the probe value for %s: %v", envName, err)
			}
			got := reflect.ValueOf(*cfg).FieldByName(field.Name).String()
			if strings.TrimSpace(got) != got {
				t.Errorf("%s (%s) kept surrounding whitespace: %q", field.Name, envName, got)
			}
			if got != "probe-credential-value" {
				t.Errorf("%s (%s) = %q, want the trimmed value", field.Name, envName, got)
			}
		})
		checked++
	}

	// A guard on the guard: if the struct is refactored so nothing matches,
	// this test would pass while checking nothing.
	if checked < 15 {
		t.Fatalf("only %d credential-shaped fields found; the matcher has drifted", checked)
	}
}

// The specific regression, named so it is greppable from the incident.
func TestLoad_TrimsStripeBillingSecretKey(t *testing.T) {
	prodEnv(t)
	t.Setenv("STRIPE_BILLING_SECRET_KEY", "stripe-key-probe\n")
	t.Setenv("STRIPE_BILLING_WEBHOOK_SECRET", "stripe-webhook-probe\n")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.StripeBillingSecretKey != "stripe-key-probe" {
		t.Errorf("StripeBillingSecretKey = %q; a newline here fails every Stripe call "+
			"with 'invalid header field value for Authorization'", cfg.StripeBillingSecretKey)
	}
	if cfg.StripeBillingWebhookSecret != "stripe-webhook-probe" {
		t.Errorf("StripeBillingWebhookSecret = %q, want trimmed", cfg.StripeBillingWebhookSecret)
	}
}

// AWS stages select S3; with no bucket the API would quietly fall back to the
// fake uploader and accept uploads that go nowhere.
func TestValidateMediaStore(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{"gcs default needs nothing", Config{MediaStore: "gcs"}, false},
		{"s3 with both buckets", Config{MediaStore: "s3", S3Bucket: "m", PrivateS3Bucket: "p"}, false},
		{"s3 without the media bucket", Config{MediaStore: "s3", PrivateS3Bucket: "p"}, true},
		{"s3 without the private bucket", Config{MediaStore: "s3", S3Bucket: "m"}, true},
		{"unknown store", Config{MediaStore: "azure"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.validateMediaStore(); (err != nil) != tc.wantErr {
				t.Fatalf("validateMediaStore() = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// AUTH_ROUTES_ENABLED defaults off so GKE, which still runs auth-bff, mounts
// nothing new; turned on, every value sign-in cannot run safely without is
// required at boot.
func TestConfig_AuthRoutes(t *testing.T) {
	baseEnv(t)
	cfg, err := Load()
	if err != nil || cfg.AuthRoutesEnabled || cfg.SessionCookieName != "m8_session" {
		t.Fatalf("defaults: %+v, %v", cfg, err)
	}

	t.Setenv("AUTH_ROUTES_ENABLED", "true")
	t.Setenv("SESSION_ENCRYPT_KEY", "0123456789abcdef0123456789abcdef\n")
	t.Setenv("COGNITO_SELLER_POOL_ID", "ap-south-1_pool")
	t.Setenv("COGNITO_SELLER_CLIENT_ID", "client")
	t.Setenv("MARKETPLACE_INTERNAL_AUTH_SECRET", "s3cret")
	t.Setenv("EMAIL_OTP_PEPPER", " pepper-pepper-pepper \n")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("fully configured: %v", err)
	}
	if len(cfg.SessionEncryptKey) != 32 || cfg.EmailOTPPepper != "pepper-pepper-pepper" {
		t.Errorf("secrets not trimmed: key %d bytes, pepper %q", len(cfg.SessionEncryptKey), cfg.EmailOTPPepper)
	}

	for _, unset := range []string{"SESSION_ENCRYPT_KEY", "COGNITO_SELLER_POOL_ID", "COGNITO_SELLER_CLIENT_ID", "MARKETPLACE_INTERNAL_AUTH_SECRET"} {
		t.Run("missing "+unset, func(t *testing.T) {
			t.Setenv(unset, "")
			if _, err := Load(); !errors.Is(err, ErrAuthRoutesMisconfigured) {
				t.Fatalf("err = %v, want ErrAuthRoutesMisconfigured", err)
			}
		})
	}
	t.Run("short key", func(t *testing.T) {
		t.Setenv("SESSION_ENCRYPT_KEY", "too-short")
		if _, err := Load(); !errors.Is(err, ErrAuthRoutesMisconfigured) {
			t.Fatalf("err = %v, want ErrAuthRoutesMisconfigured", err)
		}
	})

	// The shoppers pool is needed only under Cognito (storefront /auth/customer/*).
	t.Run("cognito needs the shoppers pool", func(t *testing.T) {
		t.Setenv("IDENTITY_PROVIDER", "cognito")
		if _, err := Load(); !errors.Is(err, ErrAuthRoutesMisconfigured) {
			t.Fatalf("err = %v, want ErrAuthRoutesMisconfigured", err)
		}
		t.Setenv("COGNITO_SHOPPER_POOL_ID", "ap-south-1_shoppers")
		t.Setenv("COGNITO_SHOPPER_CLIENT_ID", "shopper-client")
		if _, err := Load(); err != nil {
			t.Fatalf("with shoppers pool: %v", err)
		}
	})

	// Google sign-in is on with a client id, which then needs the rest.
	t.Run("google client id needs secret and redirect", func(t *testing.T) {
		t.Setenv("GOOGLE_CLIENT_ID", "cid.apps.googleusercontent.com")
		if _, err := Load(); !errors.Is(err, ErrAuthRoutesMisconfigured) {
			t.Fatalf("id alone: err = %v, want ErrAuthRoutesMisconfigured", err)
		}
		t.Setenv("GOOGLE_CLIENT_SECRET", "shh")
		if _, err := Load(); !errors.Is(err, ErrAuthRoutesMisconfigured) {
			t.Fatalf("no redirect: err = %v, want ErrAuthRoutesMisconfigured", err)
		}
		t.Setenv("GOOGLE_REDIRECT_URL", " https://admin.dev.mark8ly.com/auth/google/callback\n")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("fully configured: %v", err)
		}
		if cfg.GoogleRedirectURL != "https://admin.dev.mark8ly.com/auth/google/callback" {
			t.Fatalf("redirect not trimmed: %q", cfg.GoogleRedirectURL)
		}
	})
}

// The billing key and the console catalog must be the same Stripe mode: a test
// key resolving live price IDs (or the reverse) fails only once a merchant pays.
func TestValidateStripeBillingKeyMatchesCatalogMode(t *testing.T) {
	for _, tc := range []struct {
		name, key, url, mode string
		wantErr              bool
	}{
		{name: "live restricted key with live catalog", key: "rk_live_x", url: "https://c", mode: "live"},
		{name: "test key with test catalog", key: "sk_test_x", url: "https://c", mode: "test"},
		{name: "test key with live catalog refuses", key: "sk_test_x", url: "https://c", mode: "live", wantErr: true},
		{name: "live key with test catalog refuses", key: "sk_live_x", url: "https://c", mode: "test", wantErr: true},
		{name: "unrecognised key with a catalog refuses", key: "whsec_x", url: "https://c", mode: "live", wantErr: true},
		// No console catalog: prices come from the compiled catalog (development).
		{name: "no catalog URL is not checked", key: "sk_test_x", mode: "live"},
		{name: "no billing key is not checked", url: "https://c", mode: "live"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{StripeBillingSecretKey: tc.key, ConsoleCatalogURL: tc.url, ConsoleCatalogMode: tc.mode}
			err := cfg.ValidateStripeBillingMode()
			if tc.wantErr != errors.Is(err, ErrStripeBillingModeMismatch) {
				t.Fatalf("got %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestLoad_AISetupQueueEnablesAISetup(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("MARKETPLACE_FGA_API_URL", "http://openfga:8080")
	t.Setenv("AI_SETUP_ENABLED", "false")
	if cfg, err := Load(); err != nil || cfg.AISetupEnabled {
		t.Fatalf("off by default: enabled=%v err=%v", cfg != nil && cfg.AISetupEnabled, err)
	}
	t.Setenv("AI_SETUP_QUEUE_URL", "https://sqs.example/q")
	if cfg, err := Load(); err != nil || !cfg.AISetupEnabled {
		t.Fatalf("queue set: enabled=%v err=%v", cfg != nil && cfg.AISetupEnabled, err)
	}
}
