//go:build integration

package onboarding

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/testdb"
	"github.com/mark8ly/marketplace-api/internal/platform/store"
	"github.com/mark8ly/marketplace-api/internal/platform/tenant"
)

// The owner must be a member of the new tenant when Complete returns, without
// waiting for the outbox drainer. The admin switches into the tenant straight
// after completing onboarding; before this, that call got 403 until the
// Backend's drainer caught up (prod, 2026-12-10).
func TestIntegration_Complete_OwnerIsMemberBeforeReturning(t *testing.T) {
	db := testdb.NewDB(t, "outbox_events", "verification_tokens", "onboarding_sessions", "stores", "tenants")
	owners := authz.NewFake()
	repo := NewRepository(db)
	svc := NewService(Config{
		DB:           db,
		Repo:         repo,
		TenantRepo:   tenant.NewRepository(db),
		StoreRepo:    store.NewRepository(db),
		Sender:       notification.NoopSender{},
		EmailFrom:    "noreply@test.local",
		SupportEmail: "help@test.local",
		Provisioner:  &stubOwnerProvisioner{uid: "owner-now-1"},
		Owners:       owners,
	})

	ctx := context.Background()
	now := time.Now()
	sess := &Session{Email: "founder@owner-now.local", Draft: json.RawMessage(`{}`), Status: StatusInProgress, EmailVerifiedAt: &now}
	if err := repo.Create(ctx, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	res, err := svc.Complete(ctx, CompleteRequest{
		SessionID: sess.ID, BusinessName: "Owner Now Co", Slug: "owner-now", OwnerEmail: "founder@owner-now.local",
		CountryCode: "AU", CurrencyCode: "AUD", Timezone: "Australia/Sydney",
		FirstName: "Ada", LastName: "Lovelace", Password: "Not-A-Real-Password-1!",
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	// No drainer tick: the writes must already be there.
	if !owners.HasOwnership("owner-now-1", res.TenantID) {
		t.Error("owner (uid) is not a member when Complete returns; /auth/switch-tenant would 403")
	}
	if !owners.HasOwnership("founder@owner-now.local", res.TenantID) {
		t.Error("owner (email) is not a member when Complete returns")
	}
}

// A failing immediate write must not fail onboarding: the outbox still holds
// the event and retries it.
func TestIntegration_Complete_OwnerWriteFailureIsNotFatal(t *testing.T) {
	db := testdb.NewDB(t, "outbox_events", "verification_tokens", "onboarding_sessions", "stores", "tenants")
	owners := authz.NewFake()
	owners.FailNextWrites(10)
	repo := NewRepository(db)
	svc := NewService(Config{
		DB: db, Repo: repo, TenantRepo: tenant.NewRepository(db), StoreRepo: store.NewRepository(db),
		Sender: notification.NoopSender{}, EmailFrom: "noreply@test.local", SupportEmail: "help@test.local",
		Provisioner: &stubOwnerProvisioner{uid: "owner-now-2"}, Owners: owners,
	})
	ctx := context.Background()
	now := time.Now()
	sess := &Session{Email: "founder@owner-fail.local", Draft: json.RawMessage(`{}`), Status: StatusInProgress, EmailVerifiedAt: &now}
	if err := repo.Create(ctx, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if _, err := svc.Complete(ctx, CompleteRequest{
		SessionID: sess.ID, BusinessName: "Owner Fail Co", Slug: "owner-fail", OwnerEmail: "founder@owner-fail.local",
		CountryCode: "AU", CurrencyCode: "AUD", Timezone: "Australia/Sydney",
		FirstName: "Ada", LastName: "Lovelace", Password: "Not-A-Real-Password-1!",
	}); err != nil {
		t.Fatalf("Complete failed because the immediate membership write failed: %v", err)
	}
	var queued int64
	if err := db.Table("outbox_events").Where("kind = ?", FGAOutboxKind).Count(&queued).Error; err != nil {
		t.Fatal(err)
	}
	if queued != 1 {
		t.Errorf("membership outbox events = %d, want 1 (the retry path)", queued)
	}
}
