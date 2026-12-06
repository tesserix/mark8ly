package main

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/platform/identity"
)

// fakeLinker stands in for *identity.Cognito (whose own tests cover the
// Cognito calls); it keeps the email → user mapping and every password.
type fakeLinker struct {
	mapped    map[string]string
	passwords []string
	resets    []string
}

func (f *fakeLinker) LinkExisting(_ context.Context, email, userID, password string) error {
	if id, ok := f.mapped[strings.ToLower(email)]; ok && id != userID {
		return identity.ErrLinkConflict
	}
	f.mapped[strings.ToLower(email)] = userID
	f.passwords = append(f.passwords, password)
	return nil
}

func (f *fakeLinker) SendPasswordResetCode(_ context.Context, email string) error {
	f.resets = append(f.resets, email)
	return nil
}

// fakeMembers is tenant_members keyed by user id, plus the platform emails.
type fakeMembers struct {
	emails map[string][]string // user id → emails on record
	rows   map[string]string   // "tenant:role" → user id
}

func (f *fakeMembers) knownEmails(_ context.Context, userID string) ([]string, error) {
	return slices.Clone(f.emails[userID]), nil
}

func (f *fakeMembers) rekey(_ context.Context, emails []string, userID string) (int64, error) {
	var n int64
	for k, u := range f.rows {
		if slices.Contains(emails, strings.ToLower(u)) {
			f.rows[k] = userID
			n++
		}
	}
	return n, nil
}

func TestRun_LinksRekeysAndSendsReset(t *testing.T) {
	l := &fakeLinker{mapped: map[string]string{}}
	m := &fakeMembers{
		emails: map[string][]string{"3001": {"old@example.com"}},
		rows:   map[string]string{"t1:owner": "Old@Example.com", "t2:admin": "new@example.com", "t3:owner": "3001", "t4:owner": "other@example.com"},
	}
	var out bytes.Buffer

	for i := range 2 { // the second run proves it is idempotent
		if err := run(context.Background(), &out, l, m, " new@example.com ", "3001"); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	if l.mapped["new@example.com"] != "3001" || len(l.mapped) != 1 {
		t.Fatalf("mapping = %v", l.mapped)
	}
	want := map[string]string{"t1:owner": "3001", "t2:admin": "3001", "t3:owner": "3001", "t4:owner": "other@example.com"}
	if !maps.Equal(m.rows, want) {
		t.Fatalf("rows = %v, want %v", m.rows, want)
	}
	if !slices.Equal(l.resets, []string{"new@example.com", "new@example.com"}) {
		t.Fatalf("resets = %v, want one per run", l.resets)
	}
	if !strings.Contains(out.String(), "moved 2 email-keyed role rows") || !strings.Contains(out.String(), "moved 0 email-keyed role rows") {
		t.Fatalf("output = %q", out.String())
	}
	for _, p := range l.passwords {
		if len(p) < 32 {
			t.Errorf("password is %d characters, want 32+", len(p))
		}
		if strings.Contains(out.String(), p) {
			t.Fatal("the password appears in the output")
		}
	}
	if l.passwords[0] == l.passwords[1] {
		t.Fatal("password is not random")
	}
}

func TestRun_NoOldEmailRekeysLoginEmailOnly(t *testing.T) {
	l := &fakeLinker{mapped: map[string]string{}}
	m := &fakeMembers{rows: map[string]string{"t1:owner": "new@example.com"}}
	var out bytes.Buffer
	if err := run(context.Background(), &out, l, m, "new@example.com", "3001"); err != nil {
		t.Fatal(err)
	}
	if m.rows["t1:owner"] != "3001" || !strings.Contains(out.String(), "no old email on record") {
		t.Fatalf("rows = %v, output = %q", m.rows, out.String())
	}
}

func TestRun_ConflictingMappingFailsBeforeAnythingElse(t *testing.T) {
	l := &fakeLinker{mapped: map[string]string{"new@example.com": "9999"}}
	m := &fakeMembers{rows: map[string]string{"t1:owner": "new@example.com"}}
	err := run(context.Background(), &bytes.Buffer{}, l, m, "new@example.com", "3001")
	if !errors.Is(err, identity.ErrLinkConflict) {
		t.Fatalf("err = %v, want ErrLinkConflict", err)
	}
	if m.rows["t1:owner"] != "new@example.com" || len(l.resets) != 0 {
		t.Fatalf("conflict still rekeyed %v or sent a reset %v", m.rows, l.resets)
	}
}

func TestRun_RejectsAnEmailAsTheUserID(t *testing.T) {
	l := &fakeLinker{mapped: map[string]string{}}
	if err := run(context.Background(), &bytes.Buffer{}, l, &fakeMembers{}, "new@example.com", "old@example.com"); err == nil {
		t.Fatal("want an error")
	}
	if len(l.mapped) != 0 {
		t.Fatal("linked anyway")
	}
}
