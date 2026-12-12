//go:build integration

package identity

import (
	"errors"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func TestSQLGoogleLinkOwnershipAndIsolation(t *testing.T) {
	gdb := testdb.NewDB(t, "public.seller_google_links", "public.auth_identities")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	ids := sqlIdentities{db}
	links := sqlGoogleLinks{db}
	for _, r := range []identityRow{{"sub-a", "pool", "u-a", "a@example.com"}, {"sub-b", "pool", "u-b", "b@example.com"}, {"sub-c", "other", "u-c", "a@example.com"}} {
		if err := ids.insert(ctx, r.sub, r.pool, r.userID, r.email); err != nil {
			t.Fatal(err)
		}
	}
	if err := links.bind(ctx, "pool", "u-a", "wrong@example.com", "g-a"); !errors.Is(err, ErrLinkConflict) {
		t.Fatalf("wrong email: %v", err)
	}
	if err := links.bind(ctx, "pool", "u-a", "A@Example.com", "g-a"); err != nil {
		t.Fatal(err)
	}
	if allowed, err := links.passwordAllowed(ctx, "pool", "a@example.com"); err != nil || allowed {
		t.Fatalf("password allowed: %v %v", allowed, err)
	}
	if allowed, err := links.passwordAllowed(ctx, "other", "a@example.com"); err != nil || !allowed {
		t.Fatalf("other pool: %v %v", allowed, err)
	}
	if err := links.bind(ctx, "pool", "u-a", "a@example.com", "g-a"); err != nil {
		t.Fatal(err)
	}
	if err := links.bind(ctx, "pool", "u-b", "b@example.com", "g-a"); !errors.Is(err, ErrLinkConflict) {
		t.Fatalf("Google identity reused: %v", err)
	}
	if err := links.bind(ctx, "pool", "u-a", "a@example.com", "g-b"); !errors.Is(err, ErrLinkConflict) {
		t.Fatalf("Google identity replaced: %v", err)
	}
	link, err := links.get(ctx, "pool", "u-a")
	if err != nil || link.Subject != "g-a" || link.PasswordRemoved {
		t.Fatalf("pending link: %+v %v", link, err)
	}
	if err := links.removedPassword(ctx, "pool", "u-a"); err != nil {
		t.Fatal(err)
	}
	link, err = links.get(ctx, "pool", "u-a")
	if err != nil || !link.PasswordRemoved {
		t.Fatalf("cleanup not saved: %+v %v", link, err)
	}
	if err := ids.delete(ctx, "sub-a"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM public.seller_google_links").Scan(&n); err != nil || n != 0 {
		t.Fatalf("account deletion left link: %d %v", n, err)
	}
}

func TestGoogleOnlyConversionWithPersistedPolicy(t *testing.T) {
	gdb := testdb.NewDB(t, "public.seller_google_links", "public.auth_identities")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	api := newFakeCognito()
	c := NewCognito(api, db, testPool, testClient)
	uid, err := c.ProvisionStaff(t.Context(), "owner@example.com", "Owner", "Test", "OldPassword123!")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.LinkGoogleOnly(t.Context(), uid, "owner@example.com", "google-owner"); err != nil {
		t.Fatal(err)
	}
	methods, err := c.SignInMethods(t.Context(), uid)
	if err != nil || !methods.Google || methods.Password || methods.PasswordRemovalPending {
		t.Fatalf("wrong persisted methods: %+v %v", methods, err)
	}
	if _, _, err := c.SignIn(t.Context(), "owner@example.com", "OldPassword123!"); !errors.Is(err, idperr.ErrInvalidCredentials) {
		t.Fatalf("old password accepted: %v", err)
	}
	if err := c.ResetPassword(t.Context(), "owner@example.com", "old-code", "NewPassword123!"); !errors.Is(err, idperr.ErrInvalidOobCode) {
		t.Fatalf("reset bypassed policy: %v", err)
	}
	if err := c.ValidateGoogle(t.Context(), uid, "google-owner"); err != nil {
		t.Fatal(err)
	}
	if api.users["owner@example.com"].password == "OldPassword123!" {
		t.Fatal("Cognito credential unchanged")
	}
}
