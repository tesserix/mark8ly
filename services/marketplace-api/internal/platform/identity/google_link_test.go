package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode"

	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

type memoryGoogleLinks struct {
	subject string
	removed bool
	err     error
}

func (m *memoryGoogleLinks) get(context.Context, string, string) (googleLink, error) {
	return googleLink{Subject: m.subject, PasswordRemoved: m.removed}, m.err
}
func (m *memoryGoogleLinks) bind(_ context.Context, _, _, _, subject string) error {
	if m.err != nil {
		return m.err
	}
	if m.subject != "" && m.subject != subject {
		return ErrLinkConflict
	}
	m.subject = subject
	return nil
}
func (m *memoryGoogleLinks) removedPassword(context.Context, string, string) error {
	m.removed = true
	return m.err
}
func (m *memoryGoogleLinks) passwordAllowed(context.Context, string, string) (bool, error) {
	return m.subject == "", m.err
}

func TestGoogleOnlyAccountRefusesPasswordAndReset(t *testing.T) {
	c, api, _ := newTestCognito()
	if _, err := c.ProvisionStaff(t.Context(), "owner@example.com", "Owner", "Test", "OldPassword123!"); err != nil {
		t.Fatal(err)
	}
	c.links = &memoryGoogleLinks{subject: "google-owner", removed: true}
	api.calls = nil
	if _, _, err := c.SignIn(t.Context(), "owner@example.com", "OldPassword123!"); !errors.Is(err, idperr.ErrInvalidCredentials) {
		t.Fatalf("password login: %v", err)
	}
	if err := c.SendPasswordResetCode(t.Context(), "owner@example.com"); !errors.Is(err, idperr.ErrUserNotFound) {
		t.Fatalf("reset request: %v", err)
	}
	if err := c.ResetPassword(t.Context(), "owner@example.com", "123456", "AnotherPassword123!"); !errors.Is(err, idperr.ErrInvalidOobCode) {
		t.Fatalf("reset redemption: %v", err)
	}
	if len(api.calls) != 0 {
		t.Fatalf("Cognito called for a disabled password: %v", api.calls)
	}
}

func TestLinkGoogleOnlyReplacesOldCredentialAndIsRetryable(t *testing.T) {
	c, api, _ := newTestCognito()
	uid, err := c.ProvisionStaff(t.Context(), "owner@example.com", "Owner", "Test", "OldPassword123!")
	if err != nil {
		t.Fatal(err)
	}
	links := &memoryGoogleLinks{}
	c.links = links
	api.setPasswordErr = errors.New("Cognito unavailable")
	if err := c.LinkGoogleOnly(t.Context(), uid, "owner@example.com", "google-owner"); err == nil {
		t.Fatal("cleanup failure reported as success")
	}
	if links.subject != "google-owner" || links.removed {
		t.Fatal("verified Google identity must survive cleanup failure")
	}
	if _, _, err := c.SignIn(t.Context(), "owner@example.com", "OldPassword123!"); !errors.Is(err, idperr.ErrInvalidCredentials) {
		t.Fatalf("password accepted during cleanup: %v", err)
	}
	api.setPasswordErr = nil
	if err := c.LinkGoogleOnly(t.Context(), uid, "owner@example.com", "google-owner"); err != nil {
		t.Fatal(err)
	}
	if !links.removed || api.users["owner@example.com"].password == "OldPassword123!" {
		t.Fatal("old Cognito password was not replaced")
	}
	replacement := api.users["owner@example.com"].password
	if len(replacement) < 64 || strings.IndexFunc(replacement, unicode.IsUpper) < 0 || strings.IndexFunc(replacement, unicode.IsLower) < 0 || strings.IndexFunc(replacement, unicode.IsDigit) < 0 || !strings.ContainsAny(replacement, "!@#$%^&*") {
		t.Fatal("replacement does not satisfy password policy")
	}
	if err := c.ValidateGoogle(t.Context(), uid, "google-owner"); err != nil {
		t.Fatal(err)
	}
	if err := c.ValidateGoogle(t.Context(), uid, "other-google"); !errors.Is(err, idperr.ErrInvalidCredentials) {
		t.Fatalf("different Google identity accepted: %v", err)
	}
	api.calls = nil
	if err := c.LinkGoogleOnly(t.Context(), uid, "owner@example.com", "google-owner"); err != nil {
		t.Fatal(err)
	}
	for _, call := range api.calls {
		if call == "AdminSetUserPassword" {
			t.Fatal("completed conversion changed credential again")
		}
	}
}

func TestGoogleOnlyPolicyUnavailableFailsClosed(t *testing.T) {
	c, api, _ := newTestCognito()
	c.links = &memoryGoogleLinks{err: errors.New("database unavailable")}
	if _, _, err := c.SignIn(t.Context(), "owner@example.com", "OldPassword123!"); !errors.Is(err, idperr.ErrUnavailable) {
		t.Fatalf("sign in: %v", err)
	}
	if err := c.ResetPassword(t.Context(), "owner@example.com", "123456", "Password123!"); !errors.Is(err, idperr.ErrUnavailable) {
		t.Fatalf("reset: %v", err)
	}
	if len(api.calls) != 0 {
		t.Fatal("identity policy failure reached Cognito")
	}
}

func TestGoogleOnlyPolicyBlocksAppleAndUnverifiedSubjects(t *testing.T) {
	c, _, _ := newTestCognito()
	c.links = &memoryGoogleLinks{subject: "google-owner", removed: true}
	for _, candidate := range []struct{ provider, subject string }{{"apple", "apple-owner"}, {"google", "other-owner"}, {"google", ""}} {
		if err := c.ValidateSocial(t.Context(), "uid", candidate.provider, candidate.subject); !errors.Is(err, idperr.ErrInvalidCredentials) {
			t.Fatalf("accepted %s: %v", candidate.provider, err)
		}
	}
}
