package appcreds

import (
	"errors"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
)

func TestClientSM(t *testing.T) {
	sm := NewClientSM(carriersecrets.NewFakeClient(), "mark8ly")
	tenant := "11111111-1111-4111-8111-111111111111"
	name := Path("mark8ly", tenant, CredTypeAppleP8)

	if _, err := sm.AccessLatest(t.Context(), name); !errors.Is(err, ErrSMNotFound) {
		t.Fatalf("missing: got %v, want ErrSMNotFound", err)
	}
	if err := sm.CreateOrAddVersion(t.Context(), name, []byte("pem")); err != nil {
		t.Fatal(err)
	}
	if got, err := sm.AccessLatest(t.Context(), name); err != nil || string(got) != "pem" {
		t.Fatalf("got %q, %v", got, err)
	}
	if err := sm.Delete(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{Path("other", tenant, CredTypeAppleP8), Path("mark8ly", "../x", CredTypeAppleP8)} {
		if err := sm.CreateOrAddVersion(t.Context(), bad, []byte("x")); err == nil {
			t.Fatalf("want %q rejected", bad)
		}
	}
}
