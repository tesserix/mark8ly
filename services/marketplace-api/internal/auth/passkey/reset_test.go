package passkey

import (
	"context"
	"errors"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
)

type resetFake struct {
	creds   []Credential
	order   []string
	events  []audit.Event
	lookErr error
}

func (f *resetFake) UserIDForEmailInPool(_ context.Context, pool, email string) (string, error) {
	if f.lookErr != nil {
		return "", f.lookErr
	}
	if pool != "sellers" || email != "a@example.com" {
		return "", ErrNotFound
	}
	return "u-1", nil
}
func (f *resetFake) ListForUser(context.Context, string) ([]Credential, error) { return f.creds, nil }
func (f *resetFake) RemoveAllForUser(context.Context, string) ([]string, error) {
	f.order = append(f.order, "remove")
	var ids []string
	for _, c := range f.creds {
		ids = append(ids, c.ID)
	}
	return ids, nil
}
func (f *resetFake) RevokeByPasskey(_ context.Context, _, id string) (int64, error) {
	f.order = append(f.order, "revoke "+id)
	return 1, nil
}
func (f *resetFake) ListMemberTenants(context.Context, string) ([]string, error) {
	return []string{"t-1"}, nil
}

func newReset(f *resetFake) *ResetRemover {
	return &ResetRemover{Store: f, Sessions: f, Pool: "sellers", Tenants: f, Emit: func(e audit.Event) { f.events = append(f.events, e) }}
}

func TestResetRemoverRevokesThenRemovesAndAudits(t *testing.T) {
	f := &resetFake{creds: []Credential{{ID: "p1"}, {ID: "p2"}}}
	n, err := newReset(f).RemoveAllForEmail(context.Background(), "a@example.com")
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if got := f.order; len(got) != 3 || got[0] != "revoke p1" || got[1] != "revoke p2" || got[2] != "remove" {
		t.Fatalf("order %v", got)
	}
	if len(f.events) != 2 || f.events[0].Action != "user.passkey_removed" || f.events[0].Metadata["reason"] != "password_reset" || f.events[0].TenantID != "t-1" {
		t.Fatalf("events %+v", f.events)
	}
}

func TestResetRemoverNothingToRemove(t *testing.T) {
	for name, f := range map[string]*resetFake{"no passkeys": {}, "unknown email or other pool": {lookErr: ErrNotFound}} {
		n, err := newReset(f).RemoveAllForEmail(context.Background(), "a@example.com")
		if err != nil || n != 0 || len(f.order) != 0 || len(f.events) != 0 {
			t.Fatalf("%s: n=%d err=%v order=%v events=%v", name, n, err, f.order, f.events)
		}
	}
	if _, err := newReset(&resetFake{lookErr: errors.New("db")}).RemoveAllForEmail(context.Background(), "a@example.com"); err == nil {
		t.Fatal("lookup error must surface")
	}
}
