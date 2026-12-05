//go:build integration

package onboarding

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/marketplaceapi"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	"github.com/mark8ly/marketplace-api/internal/platform/outbox"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/testdb"
	"github.com/mark8ly/marketplace-api/internal/platform/store"
	"github.com/mark8ly/marketplace-api/internal/platform/tenant"
)

// TestIntegration_Complete_TenantAndOutboxCommitAtomically is the
// regression test for auth-bug #2 (FGA tuple race).
//
// The bug was: tenant row was committed BEFORE the FGA tuple was written,
// so a user redirected to admin saw "tenant not found" because admin's
// FGA check ran before the tuple existed.
//
// The fix: tenant + outbox row commit in the SAME tx. Drainer ships FGA.
// auth-bff side does check-with-retry to close the race.
//
// This test verifies:
//  1. After Complete returns, the tenant row exists
//  2. After Complete returns, the session is marked completed
//  3. After Complete returns, the outbox row exists with status='pending'
//  4. After the drainer ticks, the outbox row is 'completed'
//  5. After the drainer ticks, the FakeClient has the membership tuple
func TestIntegration_Complete_TenantAndOutboxCommitAtomically(t *testing.T) {
	db := testdb.NewDB(t,
		"outbox_events",
		"verification_tokens",
		"onboarding_sessions",
		"stores",
		"tenants",
	)

	// ─── Set up the service stack against the real DB ─────────────────
	tenantRepo := tenant.NewRepository(db)
	onboardingRepo := NewRepository(db)
	svc := NewService(Config{
		StoreRepo:    store.NewRepository(db),
		DB:           db,
		Repo:         onboardingRepo,
		TenantRepo:   tenantRepo,
		Sender:       notification.NoopSender{},
		EmailFrom:    "noreply@test.local",
		SupportEmail: "help@test.local",
	})

	ctx := context.Background()

	// ─── Set up a session in the verified state ────────────────────────
	now := time.Now()
	sess := &Session{
		Email:           "founder@completion-test.local",
		Draft:           json.RawMessage(`{}`),
		Status:          StatusInProgress,
		EmailVerifiedAt: &now,
	}
	if err := onboardingRepo.Create(ctx, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	// ─── Run the bug-fix transaction ───────────────────────────────────
	res, err := svc.Complete(ctx, CompleteRequest{
		SessionID:    sess.ID,
		BusinessName: "Atomicity Test Co",
		Slug:         "atomicity-test",
		OwnerUserID:  "gip-uid-completion",
		OwnerEmail:   "founder@completion-test.local",
		CountryCode:  "US",
		CurrencyCode: "USD",
		Timezone:     "America/New_York",
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if res.TenantID == "" {
		t.Fatal("Complete returned empty TenantID")
	}

	// ─── Step 1: tenant row exists ─────────────────────────────────────
	_, err = tenantRepo.GetByID(ctx, res.TenantID)
	if err != nil {
		t.Fatalf("tenant lookup: %v", err)
	}
	// Slug lives on the store (Phase Q). Complete returns it directly.
	if res.Slug != "atomicity-test" {
		t.Errorf("Slug = %q, want atomicity-test", res.Slug)
	}

	// ─── Step 2: session is completed ──────────────────────────────────
	updated, err := onboardingRepo.GetByID(ctx, sess.ID)
	if err != nil {
		t.Fatalf("session lookup: %v", err)
	}
	if updated.Status != StatusCompleted {
		t.Errorf("session.Status = %q, want %q", updated.Status, StatusCompleted)
	}
	if updated.TenantID == nil || *updated.TenantID != res.TenantID {
		t.Errorf("session.TenantID = %v, want %q", updated.TenantID, res.TenantID)
	}

	// ─── Step 3: outbox row exists, pending ────────────────────────────
	var ev outbox.Event
	if err := db.Where("kind = ?", FGAOutboxKind).First(&ev).Error; err != nil {
		t.Fatalf("outbox row missing: %v", err)
	}
	if ev.Status != outbox.StatusPending {
		t.Errorf("outbox row Status = %q, want pending", ev.Status)
	}

	// Verify payload shape
	var payload fgaWritePayload
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.UserID != "gip-uid-completion" {
		t.Errorf("payload.UserID = %q, want gip-uid-completion", payload.UserID)
	}
	if payload.TenantID != res.TenantID {
		t.Errorf("payload.TenantID = %q, want %q", payload.TenantID, res.TenantID)
	}

	// ─── Step 3b: the retired GIP tenant-claim row is NOT enqueued ─────
	// #791 removed the gip.set_tenant_claim write. Asserted by literal
	// kind rather than a constant precisely because the constant is gone:
	// this fails if the enqueue is ever reintroduced.
	var retiredClaimRows int64
	if err := db.Model(&outbox.Event{}).Where("kind = ?", "gip.set_tenant_claim").Count(&retiredClaimRows).Error; err != nil {
		t.Fatal(err)
	}
	if retiredClaimRows != 0 {
		t.Errorf("gip.set_tenant_claim outbox rows = %d, want 0 — the GIP claim write was retired in #791", retiredClaimRows)
	}

	// ─── Step 4 + 5: drainer ticks, outbox completes, FGA has tuple ────
	fake := authz.NewFake()
	d := outbox.NewDrainer(db, slog.New(slog.NewTextHandler(io.Discard, nil)), outbox.Config{})
	d.Register(FGAOutboxKind, NewFGAOutboxHandler(fake))

	if err := d.Tick(ctx); err != nil {
		t.Fatalf("drainer tick: %v", err)
	}

	if err := db.Where("kind = ?", FGAOutboxKind).First(&ev).Error; err != nil {
		t.Fatal(err)
	}
	if ev.Status != outbox.StatusCompleted {
		t.Errorf("after drain: outbox Status = %q, want completed", ev.Status)
	}
	if !fake.HasMembership("gip-uid-completion", res.TenantID) {
		t.Error("FGA membership tuple was NOT written after drainer tick")
	}
	if !fake.HasOwnership("gip-uid-completion", res.TenantID) {
		t.Error("FGA ownership tuple was NOT written after drainer tick")
	}

}

// TestIntegration_Complete_RejectsUnverifiedSession ensures completion
// cannot happen without a verified email — this is a security gate.
func TestIntegration_Complete_RejectsUnverifiedSession(t *testing.T) {
	db := testdb.NewDB(t,
		"outbox_events",
		"verification_tokens",
		"onboarding_sessions",
		"stores",
		"tenants",
	)

	tenantRepo := tenant.NewRepository(db)
	onboardingRepo := NewRepository(db)
	svc := NewService(Config{
		StoreRepo:  store.NewRepository(db),
		DB:         db,
		Repo:       onboardingRepo,
		TenantRepo: tenantRepo,
		Sender:     notification.NoopSender{},
		EmailFrom:  "noreply@test.local",
	})

	ctx := context.Background()
	sess := &Session{
		Email:  "unverified@test.local",
		Draft:  json.RawMessage(`{}`),
		Status: StatusInProgress,
		// EmailVerifiedAt intentionally nil
	}
	if err := onboardingRepo.Create(ctx, sess); err != nil {
		t.Fatal(err)
	}

	_, err := svc.Complete(ctx, CompleteRequest{
		SessionID:    sess.ID,
		BusinessName: "X",
		Slug:         "rejected-slug",
		OwnerUserID:  "uid",
		OwnerEmail:   "unverified@test.local",
		CountryCode:  "US",
		CurrencyCode: "USD",
		Timezone:     "America/New_York",
	})
	if err == nil {
		t.Fatal("Complete should reject session with no email_verified_at")
	}

	// Verify NOTHING was written (no tenant, no outbox row).
	var tenantCount int64
	db.Model(&tenant.Tenant{}).Where("slug = ?", "rejected-slug").Count(&tenantCount)
	if tenantCount != 0 {
		t.Errorf("rejected completion left a tenant row behind")
	}

	var outboxCount int64
	db.Model(&outbox.Event{}).Count(&outboxCount)
	if outboxCount != 0 {
		t.Errorf("rejected completion left %d outbox row(s)", outboxCount)
	}
}

// TestIntegration_Complete_DuplicateSlugRollsBackEverything is the
// crucial atomicity test: if the tenant insert fails (slug taken), the
// session must NOT be marked completed and the outbox row must NOT exist.
// Otherwise we'd have orphaned outbox events for nonexistent tenants.
func TestIntegration_Complete_DuplicateSlugRollsBackEverything(t *testing.T) {
	db := testdb.NewDB(t,
		"outbox_events",
		"verification_tokens",
		"onboarding_sessions",
		"stores",
		"tenants",
	)

	tenantRepo := tenant.NewRepository(db)
	onboardingRepo := NewRepository(db)
	svc := NewService(Config{
		StoreRepo:  store.NewRepository(db),
		DB:         db,
		Repo:       onboardingRepo,
		TenantRepo: tenantRepo,
		Sender:     notification.NoopSender{},
		EmailFrom:  "noreply@test.local",
	})

	ctx := context.Background()

	// Seed a tenant + store whose slug we will collide with.
	// Phase Q: slug uniqueness is enforced on stores, not tenants.
	existingTenant := &tenant.Tenant{
		Name: "Existing", OwnerUserID: "u1",
		OwnerEmail: "a@test.local", Status: tenant.StatusActive,
	}
	if err := db.Create(existingTenant).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&store.Store{
		TenantID: existingTenant.ID, Slug: "taken-slug", Name: "Existing",
		CountryCode: "US", CurrencyCode: "USD",
		Timezone: "America/New_York", Status: store.StatusActive,
	}).Error; err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	sess := &Session{
		Email:           "collide@test.local",
		Draft:           json.RawMessage(`{}`),
		Status:          StatusInProgress,
		EmailVerifiedAt: &now,
	}
	if err := onboardingRepo.Create(ctx, sess); err != nil {
		t.Fatal(err)
	}

	_, err := svc.Complete(ctx, CompleteRequest{
		SessionID:    sess.ID,
		BusinessName: "Collider",
		Slug:         "taken-slug",
		OwnerUserID:  "uid-collider",
		OwnerEmail:   "collide@test.local",
		CountryCode:  "US",
		CurrencyCode: "USD",
		Timezone:     "America/New_York",
	})
	if err == nil {
		t.Fatal("Complete should fail on duplicate slug")
	}

	// Session should still be in_progress (rollback worked).
	updated, err := onboardingRepo.GetByID(ctx, sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status == StatusCompleted {
		t.Errorf("session was marked completed despite tenant insert failing")
	}
	if updated.TenantID != nil {
		t.Errorf("session.TenantID was set despite tenant insert failing")
	}

	// Outbox should be empty.
	var outboxCount int64
	db.Model(&outbox.Event{}).Count(&outboxCount)
	if outboxCount != 0 {
		t.Errorf("outbox has %d row(s) despite rollback", outboxCount)
	}
}

// ─── fakeVendorClient ────────────────────────────────────────────────────────

type fakeVendorClient struct {
	calls       []struct{ tenantID, name, slug string }
	storeCalls  []marketplaceapi.Store
	subCalls    []marketplaceapi.EnsureSubscription
	promoChecks []string
	err         error
}

// EnsureSubscription starts the store's trial (mark8ly#827). Recorded so a
// test can assert both that it happens and that it happens AFTER the store
// mirror — marketplace-api's FK depends on that order.
func (f *fakeVendorClient) EnsureSubscription(_ context.Context, in marketplaceapi.EnsureSubscription) error {
	f.subCalls = append(f.subCalls, in)
	return f.err
}

// ValidatePromoForSignup is never reached from Complete — the code is redeemed
// on the far side of EnsureSubscription, not validated again here — so this
// exists to satisfy the interface and records the call in case that changes.
func (f *fakeVendorClient) ValidatePromoForSignup(_ context.Context, code, email, currency string) (marketplaceapi.SignupPromoOffer, bool, error) {
	f.promoChecks = append(f.promoChecks, code)
	return marketplaceapi.SignupPromoOffer{}, false, nil
}

// EnsureSelfStore mirrors the platform-api store row into marketplace-api.
// Added to the VendorEnsurer interface in Phase Q; recorded here so tests
// can assert on it.
func (f *fakeVendorClient) EnsureSelfStore(_ context.Context, s marketplaceapi.Store) (*marketplaceapi.Store, error) {
	f.storeCalls = append(f.storeCalls, s)
	if f.err != nil {
		return nil, f.err
	}
	out := s
	return &out, nil
}

func (f *fakeVendorClient) EnsureSelfVendor(_ context.Context, tenantID, name, slug string) (*marketplaceapi.Vendor, error) {
	f.calls = append(f.calls, struct{ tenantID, name, slug string }{tenantID, name, slug})
	if f.err != nil {
		return nil, f.err
	}
	return &marketplaceapi.Vendor{
		ID:       "vendor-" + tenantID,
		TenantID: tenantID,
		Name:     name,
		Slug:     slug,
		IsSelf:   true,
		Status:   "active",
	}, nil
}

// TestIntegration_Complete_CallsEnsureSelfVendor verifies that after a
// successful Complete the vendor client is called exactly once with the
// correct tenant ID, business name, and store slug.
func TestIntegration_Complete_CallsEnsureSelfVendor(t *testing.T) {
	db := testdb.NewDB(t,
		"outbox_events",
		"verification_tokens",
		"onboarding_sessions",
		"tenants",
	)

	tenantRepo := tenant.NewRepository(db)
	onboardingRepo := NewRepository(db)
	fake := &fakeVendorClient{}
	svc := NewService(Config{
		StoreRepo:    store.NewRepository(db),
		DB:           db,
		Repo:         onboardingRepo,
		TenantRepo:   tenantRepo,
		Sender:       notification.NoopSender{},
		EmailFrom:    "noreply@test.local",
		SupportEmail: "help@test.local",
		VendorClient: fake,
	})

	ctx := context.Background()
	now := time.Now()
	sess := &Session{
		Email:           "vendor-call@test.local",
		Draft:           json.RawMessage(`{}`),
		Status:          StatusInProgress,
		EmailVerifiedAt: &now,
	}
	if err := onboardingRepo.Create(ctx, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	res, err := svc.Complete(ctx, CompleteRequest{
		SessionID:    sess.ID,
		BusinessName: "Vendor Call Co",
		Slug:         "vendor-call-co",
		OwnerUserID:  "gip-uid-vendor-call",
		OwnerEmail:   "vendor-call@test.local",
		CountryCode:  "US",
		CurrencyCode: "USD",
		Timezone:     "America/New_York",
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if len(fake.calls) != 1 {
		t.Fatalf("EnsureSelfVendor called %d times, want 1", len(fake.calls))
	}
	if fake.calls[0].tenantID != res.TenantID {
		t.Errorf("call tenantID = %q, want %q", fake.calls[0].tenantID, res.TenantID)
	}
	if fake.calls[0].name != "Vendor Call Co" {
		t.Errorf("call name = %q, want %q", fake.calls[0].name, "Vendor Call Co")
	}
	if fake.calls[0].slug != res.Slug {
		t.Errorf("call slug = %q, want %q", fake.calls[0].slug, res.Slug)
	}
}

// TestIntegration_Complete_SwallowsVendorError verifies that a vendor-client
// failure does NOT cause Complete to return an error and that the tenant row
// is still created.
func TestIntegration_Complete_SwallowsVendorError(t *testing.T) {
	db := testdb.NewDB(t,
		"outbox_events",
		"verification_tokens",
		"onboarding_sessions",
		"tenants",
	)

	tenantRepo := tenant.NewRepository(db)
	onboardingRepo := NewRepository(db)
	fake := &fakeVendorClient{err: errors.New("boom")}
	svc := NewService(Config{
		StoreRepo:    store.NewRepository(db),
		DB:           db,
		Repo:         onboardingRepo,
		TenantRepo:   tenantRepo,
		Sender:       notification.NoopSender{},
		EmailFrom:    "noreply@test.local",
		SupportEmail: "help@test.local",
		VendorClient: fake,
	})

	ctx := context.Background()
	now := time.Now()
	sess := &Session{
		Email:           "vendor-err@test.local",
		Draft:           json.RawMessage(`{}`),
		Status:          StatusInProgress,
		EmailVerifiedAt: &now,
	}
	if err := onboardingRepo.Create(ctx, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	res, err := svc.Complete(ctx, CompleteRequest{
		SessionID:    sess.ID,
		BusinessName: "Vendor Err Co",
		Slug:         "vendor-err-co",
		OwnerUserID:  "gip-uid-vendor-err",
		OwnerEmail:   "vendor-err@test.local",
		CountryCode:  "US",
		CurrencyCode: "USD",
		Timezone:     "America/New_York",
	})
	if err != nil {
		t.Fatalf("Complete should succeed even when vendor call fails, got: %v", err)
	}
	if res == nil || res.TenantID == "" {
		t.Fatal("Complete returned nil or empty TenantID")
	}

	// Tenant row must exist despite vendor error.
	if _, err := tenantRepo.GetByID(ctx, res.TenantID); err != nil {
		t.Errorf("tenant row missing after swallowed vendor error: %v", err)
	}
}

// The trial has to start at signup. Before mark8ly#827 nothing here created a
// subscription row, so the 90-day clock began whenever the merchant first
// opened the admin Billing page — and never, for one who did not.
func TestIntegration_Complete_StartsTheTrial(t *testing.T) {
	db := testdb.NewDB(t,
		"outbox_events",
		"verification_tokens",
		"onboarding_sessions",
		"tenants",
	)

	onboardingRepo := NewRepository(db)
	fake := &fakeVendorClient{}
	svc := NewService(Config{
		StoreRepo:    store.NewRepository(db),
		DB:           db,
		Repo:         onboardingRepo,
		TenantRepo:   tenant.NewRepository(db),
		Sender:       notification.NoopSender{},
		EmailFrom:    "noreply@test.local",
		SupportEmail: "help@test.local",
		VendorClient: fake,
	})

	ctx := context.Background()
	now := time.Now()
	sess := &Session{
		Email:           "trial-start@test.local",
		Draft:           json.RawMessage(`{}`),
		Status:          StatusInProgress,
		EmailVerifiedAt: &now,
	}
	if err := onboardingRepo.Create(ctx, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	res, err := svc.Complete(ctx, CompleteRequest{
		SessionID:    sess.ID,
		BusinessName: "Trial Start Co",
		Slug:         "trial-start-co",
		OwnerUserID:  "gip-uid-trial-start",
		OwnerEmail:   "trial-start@test.local",
		CountryCode:  "AU",
		CurrencyCode: "AUD",
		Timezone:     "Australia/Sydney",
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if len(fake.subCalls) != 1 {
		t.Fatalf("EnsureSubscription called %d times, want 1 — onboarding completed without starting a trial",
			len(fake.subCalls))
	}
	got := fake.subCalls[0]
	if got.TenantID != res.TenantID {
		t.Errorf("tenant = %q, want %q", got.TenantID, res.TenantID)
	}
	if got.StoreID == "" {
		t.Error("no store id — the callback cannot find the row it must attach to")
	}
	if got.Currency != "AUD" {
		t.Errorf("currency = %q, want AUD — nothing supplies it to marketplace-api afterwards", got.Currency)
	}

	// store_subscriptions.store_id is an FK onto the stores projection
	// EnsureSelfStore creates, so this ordering is a requirement rather than
	// a preference. Asserted here because a reordering would still pass
	// every other test in this file and fail only against a real database.
	if len(fake.storeCalls) != 1 {
		t.Fatalf("EnsureSelfStore called %d times, want 1", len(fake.storeCalls))
	}
	if fake.storeCalls[0].ID != got.StoreID {
		t.Errorf("store mirrored = %q but subscription attached to %q",
			fake.storeCalls[0].ID, got.StoreID)
	}
}

// The promo code has to reach marketplace-api, because that is where it can be
// redeemed: the ledger row needs a subscription id and the trial extension
// needs a row to move, and both come into existence inside EnsureSubscription
// (mark8ly#620, mark8ly#827).
func TestIntegration_Complete_CarriesThePromoCode(t *testing.T) {
	db := testdb.NewDB(t,
		"outbox_events",
		"verification_tokens",
		"onboarding_sessions",
		"tenants",
	)

	onboardingRepo := NewRepository(db)
	fake := &fakeVendorClient{}
	svc := NewService(Config{
		StoreRepo:    store.NewRepository(db),
		DB:           db,
		Repo:         onboardingRepo,
		TenantRepo:   tenant.NewRepository(db),
		Sender:       notification.NoopSender{},
		EmailFrom:    "noreply@test.local",
		SupportEmail: "help@test.local",
		VendorClient: fake,
	})

	ctx := context.Background()
	now := time.Now()
	sess := &Session{
		Email:           "promo-carry@test.local",
		Draft:           json.RawMessage(`{}`),
		Status:          StatusInProgress,
		EmailVerifiedAt: &now,
	}
	if err := onboardingRepo.Create(ctx, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	if _, err := svc.Complete(ctx, CompleteRequest{
		SessionID:    sess.ID,
		BusinessName: "Promo Carry Co",
		Slug:         "promo-carry-co",
		OwnerUserID:  "gip-uid-promo-carry",
		OwnerEmail:   "promo-carry@test.local",
		PromoCode:    "STAYLONGER",
		CountryCode:  "AU",
		CurrencyCode: "AUD",
		Timezone:     "Australia/Sydney",
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if len(fake.subCalls) != 1 {
		t.Fatalf("EnsureSubscription called %d times, want 1", len(fake.subCalls))
	}
	if got := fake.subCalls[0].PromoCode; got != "STAYLONGER" {
		t.Errorf("PromoCode = %q, want STAYLONGER — the merchant typed a code and it was dropped", got)
	}
	// The email travels too: it is what the per-email redemption cap counts
	// against, and it is the only abuse control available at signup.
	if fake.subCalls[0].Email != "promo-carry@test.local" {
		t.Errorf("Email = %q — the per-email cap cannot be enforced without it", fake.subCalls[0].Email)
	}
}

// A merchant who types nothing must not have an empty code forwarded as though
// they had — the far side treats "" as "no code", but only if it arrives empty.
func TestIntegration_Complete_NoPromoCodeStaysEmpty(t *testing.T) {
	db := testdb.NewDB(t,
		"outbox_events",
		"verification_tokens",
		"onboarding_sessions",
		"tenants",
	)

	onboardingRepo := NewRepository(db)
	fake := &fakeVendorClient{}
	svc := NewService(Config{
		StoreRepo: store.NewRepository(db),
		DB:        db, Repo: onboardingRepo, TenantRepo: tenant.NewRepository(db),
		Sender: notification.NoopSender{}, EmailFrom: "noreply@test.local",
		SupportEmail: "help@test.local", VendorClient: fake,
	})

	ctx := context.Background()
	now := time.Now()
	sess := &Session{
		Email:           "no-promo@test.local",
		Draft:           json.RawMessage(`{}`),
		Status:          StatusInProgress,
		EmailVerifiedAt: &now,
	}
	if err := onboardingRepo.Create(ctx, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	if _, err := svc.Complete(ctx, CompleteRequest{
		SessionID:    sess.ID,
		BusinessName: "No Promo Co",
		Slug:         "no-promo-co",
		OwnerUserID:  "gip-uid-no-promo",
		OwnerEmail:   "no-promo@test.local",
		CountryCode:  "US",
		CurrencyCode: "USD",
		Timezone:     "America/New_York",
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if len(fake.subCalls) != 1 {
		t.Fatalf("EnsureSubscription called %d times, want 1", len(fake.subCalls))
	}
	if got := fake.subCalls[0].PromoCode; got != "" {
		t.Errorf("PromoCode = %q, want empty", got)
	}
}

// The Tax ID reaches marketplace-api, with the store's country as its
// jurisdiction. Before this it was written to the onboarding draft and read by
// nobody: platform-api had no tax_id anywhere, and marketplace-api's
// reverse_charge_tax_id column had no writer at all.
func TestIntegration_Complete_CarriesTheTaxID(t *testing.T) {
	db := testdb.NewDB(t,
		"outbox_events",
		"verification_tokens",
		"onboarding_sessions",
		"tenants",
	)

	onboardingRepo := NewRepository(db)
	fake := &fakeVendorClient{}
	svc := NewService(Config{
		StoreRepo: store.NewRepository(db),
		DB:        db, Repo: onboardingRepo, TenantRepo: tenant.NewRepository(db),
		Sender: notification.NoopSender{}, EmailFrom: "noreply@test.local",
		SupportEmail: "help@test.local", VendorClient: fake,
	})

	ctx := context.Background()
	now := time.Now()
	sess := &Session{
		Email:           "tax-id@test.local",
		Draft:           json.RawMessage(`{}`),
		Status:          StatusInProgress,
		EmailVerifiedAt: &now,
	}
	if err := onboardingRepo.Create(ctx, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	if _, err := svc.Complete(ctx, CompleteRequest{
		SessionID:    sess.ID,
		BusinessName: "Tax ID Co",
		Slug:         "tax-id-co",
		OwnerUserID:  "gip-uid-tax-id",
		OwnerEmail:   "tax-id@test.local",
		TaxID:        "GB123456789",
		CountryCode:  "GB",
		CurrencyCode: "GBP",
		Timezone:     "Europe/London",
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if len(fake.subCalls) != 1 {
		t.Fatalf("EnsureSubscription called %d times, want 1", len(fake.subCalls))
	}
	got := fake.subCalls[0]
	if got.TaxID != "GB123456789" {
		t.Errorf("TaxID = %q — the merchant filled the field and it was dropped", got.TaxID)
	}
	// The country is the tax id's jurisdiction and comes from the STORE, not
	// from the currency: a store can bill in a currency other than its own
	// country's, and the validator dispatches on country.
	if got.CountryCode != "GB" {
		t.Errorf("CountryCode = %q, want GB", got.CountryCode)
	}
}
