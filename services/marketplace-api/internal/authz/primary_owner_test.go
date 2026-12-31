package authz

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

// Co-owners hold the owner role; billing writes need the primary owner (#1565).
func primaryOf(uid string, err error) func(context.Context, string) (string, string, error) {
	return func(context.Context, string) (string, string, error) { return uid, "primary@example.com", err }
}

func TestPrimaryOwner_PrimaryAllowed(t *testing.T) {
	f := NewFakeClient()
	f.Grant("p1", RoleOwner, "t1")
	mw := NewMiddleware(f, nil)
	mw.SetPrimaryOwner(primaryOf("p1", nil))
	if w := do(newRouter(mw, SubscriptionEditRole, "p1", "t1")); w.Code != http.StatusOK {
		t.Fatalf("primary owner: got %d", w.Code)
	}
}

func TestPrimaryOwner_CoOwnerRefused(t *testing.T) {
	f := NewFakeClient()
	f.Grant("c1", RoleOwner, "t1")
	mw := NewMiddleware(f, nil)
	mw.SetPrimaryOwner(primaryOf("p1", nil))
	if w := do(newRouter(mw, SubscriptionEditRole, "c1", "t1")); w.Code != http.StatusNotFound {
		t.Fatalf("co-owner on billing: got %d, want 404", w.Code)
	}
}

func TestPrimaryOwner_AdminRefused(t *testing.T) {
	f := NewFakeClient()
	f.Grant("a1", RoleAdmin, "t1")
	mw := NewMiddleware(f, nil)
	mw.SetPrimaryOwner(primaryOf("a1", nil)) // even a stale owner_user_id needs the owner role
	if w := do(newRouter(mw, SubscriptionEditRole, "a1", "t1")); w.Code != http.StatusNotFound {
		t.Fatalf("admin on billing: got %d, want 404", w.Code)
	}
}

func TestPrimaryOwner_FailsClosed(t *testing.T) {
	f := NewFakeClient()
	f.Grant("p1", RoleOwner, "t1")
	unwired := NewMiddleware(f, nil)
	if w := do(newRouter(unwired, SubscriptionEditRole, "p1", "t1")); w.Code == http.StatusOK {
		t.Fatal("no primary lookup wired must refuse")
	}
	broken := NewMiddleware(f, nil)
	broken.SetPrimaryOwner(primaryOf("", errors.New("db down")))
	if w := do(newRouter(broken, SubscriptionEditRole, "p1", "t1")); w.Code != http.StatusInternalServerError {
		t.Fatalf("lookup error: got %d, want 500", w.Code)
	}
}

func TestPrimaryOwner_OwnerTierRoutesStillOpenToCoOwners(t *testing.T) {
	if DomainsEditRole != RoleOwner || AppCredentialsEditRole != RoleOwner || APIKeysEditRole != RoleOwner {
		t.Fatal("domains, app credentials and API keys stay owner-tier")
	}
	if SubscriptionEditRole != RolePrimaryOwner {
		t.Fatal("billing is primary-only")
	}
}
