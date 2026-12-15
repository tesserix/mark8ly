package admin

import (
	"strings"
	"testing"
	"time"
)

func TestConnectState_RoundTrip(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	now := time.Unix(1_800_000_000, 0)
	tok := signConnectState(key, connectState{StoreID: "s1", TenantID: "t1", UserID: "u1", Slug: "bondi"}, now)
	got, err := verifyConnectState(key, tok, now.Add(14*time.Minute))
	if err != nil || got.StoreID != "s1" || got.TenantID != "t1" || got.UserID != "u1" || got.Slug != "bondi" {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestConnectState_RejectsExpiredTamperedOrForeign(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	now := time.Unix(1_800_000_000, 0)
	tok := signConnectState(key, connectState{StoreID: "s1", TenantID: "t1", UserID: "u1"}, now)

	if _, err := verifyConnectState(key, tok, now.Add(16*time.Minute)); err == nil {
		t.Error("expired state accepted")
	}
	payload, sig, _ := strings.Cut(tok, ".")
	if _, err := verifyConnectState(key, payload+"x."+sig, now); err == nil {
		t.Error("tampered payload accepted")
	}
	if _, err := verifyConnectState([]byte("another-key-another-key-another!"), tok, now); err == nil {
		t.Error("state signed with another key accepted")
	}
	for _, bad := range []string{"", "nodot", "a.b.c", "!!.!!"} {
		if _, err := verifyConnectState(key, bad, now); err == nil {
			t.Errorf("malformed %q accepted", bad)
		}
	}
}
