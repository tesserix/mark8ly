package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/auth/signin/deviceguard"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
)

// sent is one call the fake sender received.
type sent struct {
	key, to string
	vars    any
}

// fakeSender records every send and answers with err.
type fakeSender struct {
	calls []sent
	err   error
}

func (f *fakeSender) send(_ context.Context, key, to string, vars any) error {
	f.calls = append(f.calls, sent{key, to, vars})
	return f.err
}

// TestSendLoginCode hands the OTP to the notification sender under the
// login_otp template with its typed vars.
func TestSendLoginCode(t *testing.T) {
	f := &fakeSender{}
	c := New(Config{Send: f.send, SupportEmail: "help@mark8ly.com"})

	if err := c.SendLoginCode(context.Background(), "user@example.com", "482913", 5*time.Minute); err != nil {
		t.Fatalf("SendLoginCode: %v", err)
	}

	if len(f.calls) != 1 {
		t.Fatalf("sent %d times, want 1", len(f.calls))
	}
	got := f.calls[0]
	if got.key != "login_otp" || got.to != "user@example.com" {
		t.Errorf("key, to = %q, %q", got.key, got.to)
	}
	want := notification.LoginOTPVars{Code: "482913", ExpiresIn: "5 minutes", SupportEmail: "help@mark8ly.com"}
	if got.vars != want {
		t.Errorf("vars = %#v, want %#v", got.vars, want)
	}
}

// TestSendLoginCode_ErrorIsReturned matters more than it looks: unlike the
// device alert, a failed OTP send must fail the request, because the user
// would otherwise sit waiting for a code that will never arrive.
func TestSendLoginCode_ErrorIsReturned(t *testing.T) {
	boom := errors.New("provider down")
	f := &fakeSender{err: boom}
	c := New(Config{Send: f.send})

	err := c.SendLoginCode(context.Background(), "user@example.com", "482913", time.Minute)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the sender's error", err)
	}
}

// TestSendLoginCode_NoSender keeps local dev bootable without a
// notification sender, but must not silently pretend a code was delivered.
func TestSendLoginCode_NoSender(t *testing.T) {
	c := New(Config{})
	if err := c.SendLoginCode(context.Background(), "u@example.com", "1", time.Minute); err == nil {
		t.Fatal("expected an error when no sender is configured")
	}
}

// TestNotifyNewDevice checks the alert carries every fact the account
// holder needs to judge the sign-in.
func TestNotifyNewDevice(t *testing.T) {
	f := &fakeSender{}
	c := New(Config{
		Send:         f.send,
		SupportEmail: "help@mark8ly.com",
		SecureURL:    "https://admin.mark8ly.com/settings/security",
	})

	at := time.Date(2026, 8, 9, 1, 19, 0, 0, time.UTC)
	err := c.NotifyNewDevice(context.Background(), deviceguard.Alert{
		UserID:      "gip-abc",
		Email:       "user@example.com",
		Device:      "Chrome on macOS",
		IPAddress:   "203.0.113.9",
		Country:     "IN",
		CountryName: "India",
		At:          at,
	})
	if err != nil {
		t.Fatalf("NotifyNewDevice: %v", err)
	}

	if len(f.calls) != 1 {
		t.Fatalf("sent %d times, want 1", len(f.calls))
	}
	got := f.calls[0]
	if got.key != "new_device_login" || got.to != "user@example.com" {
		t.Errorf("key, to = %q, %q", got.key, got.to)
	}
	vars, ok := got.vars.(notification.NewDeviceLoginVars)
	if !ok {
		t.Fatalf("vars is %T", got.vars)
	}
	if vars.Device != "Chrome on macOS" || vars.CountryName != "India" || vars.IPAddress != "203.0.113.9" ||
		vars.SecureURL != "https://admin.mark8ly.com/settings/security" || vars.SupportEmail != "help@mark8ly.com" {
		t.Errorf("vars = %#v", vars)
	}
	if !strings.Contains(vars.At, "2026") {
		t.Errorf("At = %q, want a formatted timestamp", vars.At)
	}
}

// TestNotifyNewDevice_NoEmail short-circuits rather than sending to an
// empty recipient.
func TestNotifyNewDevice_NoEmail(t *testing.T) {
	f := &fakeSender{}
	c := New(Config{Send: f.send})
	err := c.NotifyNewDevice(context.Background(), deviceguard.Alert{UserID: "u", Device: "d"})
	if err == nil {
		t.Fatal("expected an error for a missing recipient")
	}
	if len(f.calls) != 0 {
		t.Errorf("sent %d times, want 0", len(f.calls))
	}
}

// TestClientSatisfiesNotifier is the wiring guarantee — deviceguard takes
// the interface, and this is what gets injected in main.
func TestClientSatisfiesNotifier(t *testing.T) {
	var _ deviceguard.Notifier = (*Client)(nil)
}

// TestHumaniseTTL covers the copy that goes in front of users.
func TestHumaniseTTL(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want string
	}{
		{5 * time.Minute, "5 minutes"},
		{time.Minute, "1 minute"},
		{90 * time.Second, "2 minutes"},
		{30 * time.Second, "1 minute"},
		{time.Hour, "60 minutes"},
	}
	for _, tt := range tests {
		if got := humaniseTTL(tt.in); got != tt.want {
			t.Errorf("humaniseTTL(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestNotifyPasskeyAdded sends passkey_added, filling the links the
// caller leaves out from the client's config.
func TestNotifyPasskeyAdded(t *testing.T) {
	f := &fakeSender{}
	c := New(Config{Send: f.send, SupportEmail: "help@mark8ly.com", SecureURL: "https://admin.mark8ly.com/settings/security"})

	if err := c.NotifyPasskeyAdded(context.Background(), "user@example.com", notification.PasskeyAddedVars{Device: "iCloud Keychain", At: "now"}); err != nil {
		t.Fatal(err)
	}
	want := notification.PasskeyAddedVars{Device: "iCloud Keychain", At: "now", SecureURL: "https://admin.mark8ly.com/settings/security", SupportEmail: "help@mark8ly.com"}
	if len(f.calls) != 1 || f.calls[0].key != "passkey_added" || f.calls[0].to != "user@example.com" || f.calls[0].vars != want {
		t.Fatalf("calls = %#v", f.calls)
	}
}
