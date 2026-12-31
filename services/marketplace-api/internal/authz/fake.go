package authz

import (
	"context"
	"errors"
	"sync"
)

// errUnknownRole mirrors the real client's fmt.Errorf("authz: unknown
// role %q", role) closely enough for tests — FakeClient callers assert
// on error presence, not message text.
var errUnknownRole = errors.New("authz: unknown role")

// FakeClient is an in-memory Client used by unit tests. It mirrors the
// derived-relation semantics of the real OpenFGA model: granting `owner`
// implies `admin` implies `staff` implies `viewer` implies `member`.
//
// FakeClient is safe for concurrent use.
type FakeClient struct {
	mu sync.RWMutex
	// granted[userID][tenantID] = highest direct role (or "" if none)
	granted map[string]map[string]Role
}

// NewFakeClient returns an empty FakeClient.
func NewFakeClient() *FakeClient {
	return &FakeClient{granted: map[string]map[string]Role{}}
}

// Grant assigns a role to a user on a tenant. If the user already has a
// higher role, the call is a no-op (matching real-world "promote up
// only" semantics).
func (f *FakeClient) Grant(userID string, role Role, tenantID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.granted[userID]; !ok {
		f.granted[userID] = map[string]Role{}
	}
	existing := f.granted[userID][tenantID]
	if role.HigherOrEqual(existing) {
		f.granted[userID][tenantID] = role
	}
}

// Owners lists the users holding owner on the tenant.
func (f *FakeClient) Owners(tenantID string) []string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var out []string
	for uid, m := range f.granted {
		if m[tenantID] == RoleOwner {
			out = append(out, uid)
		}
	}
	return out
}

// Revoke removes any role the user holds on the tenant.
func (f *FakeClient) Revoke(userID, tenantID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if m, ok := f.granted[userID]; ok {
		delete(m, tenantID)
	}
}

func (f *FakeClient) Check(_ context.Context, userID, relation, tenantID string) (bool, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	role, ok := f.granted[userID][tenantID]
	if !ok || role == "" {
		return false, nil
	}
	switch relation {
	case "owner":
		return role == RoleOwner, nil
	case "admin":
		return role == RoleOwner || role == RoleAdmin, nil
	case "staff":
		return role == RoleOwner || role == RoleAdmin || role == RoleStaff, nil
	case "viewer":
		return role == RoleOwner || role == RoleAdmin || role == RoleStaff || role == RoleViewer, nil
	case "cashier":
		return role == RoleCashier, nil
	case "can_sell_in_store":
		return role == RoleCashier || role.HigherOrEqual(RoleStaff), nil
	case "member":
		return true, nil
	}
	return false, nil
}

func (f *FakeClient) CheckMembership(ctx context.Context, userID, tenantID string) (bool, error) {
	return f.Check(ctx, userID, "member", tenantID)
}

func (f *FakeClient) GetRole(_ context.Context, userID, tenantID string) (Role, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	role, ok := f.granted[userID][tenantID]
	if !ok {
		return "", nil
	}
	return role, nil
}

// WriteRole grants role to userID on tenantID, exercising the same
// "promote up only" semantics as Grant — repeated calls with the same or
// a lower role are no-ops, matching the real client's idempotent tuple
// write (see client.go's isAlreadyExistsError tolerance).
func (f *FakeClient) WriteRole(_ context.Context, userID string, role Role, tenantID string) error {
	if _, ok := rolePriority[role]; !ok {
		return errUnknownRole
	}
	f.Grant(userID, role, tenantID)
	return nil
}
