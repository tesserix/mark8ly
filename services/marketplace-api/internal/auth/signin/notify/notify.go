// Package notify sends the security emails on the login path through the
// platform notification sender, in-process: the one-time sign-in code, the
// unrecognised-device alert and the "passkey added" alert.
//
// The two have opposite failure semantics on purpose. A failed OTP send
// must fail the request — the user is about to wait for a code that will
// never arrive, so telling them now is strictly better. A failed device
// alert must not, because the sign-in itself already succeeded and
// refusing it after the fact helps nobody; deviceguard swallows and logs.
package notify

import (
	"context"
	"fmt"
	"time"

	"github.com/mark8ly/marketplace-api/internal/auth/signin/deviceguard"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
)

// SendFunc renders the template key with vars and delivers it to to.
// (*notification.Handler).Send is the production one.
type SendFunc func(ctx context.Context, key, to string, vars any) error

// Config holds the client's dependencies. A nil Send disables the client,
// and every call then returns an error rather than succeeding silently — a
// security email that quietly vanishes is worse than a loud failure.
type Config struct {
	Send         SendFunc
	SupportEmail string
	SecureURL    string
}

// Client sends the login-path security emails.
type Client struct {
	send         SendFunc
	supportEmail string
	secureURL    string
}

// New constructs a Client.
func New(cfg Config) *Client {
	return &Client{send: cfg.Send, supportEmail: cfg.SupportEmail, secureURL: cfg.SecureURL}
}

// SendLoginCode delivers the one-time sign-in code.
func (c *Client) SendLoginCode(ctx context.Context, email, code string, ttl time.Duration) error {
	return c.deliver(ctx, "login_otp", email, notification.LoginOTPVars{
		Code:         code,
		ExpiresIn:    humaniseTTL(ttl),
		SupportEmail: c.supportEmail,
	})
}

// NotifyNewDevice implements deviceguard.Notifier.
func (c *Client) NotifyNewDevice(ctx context.Context, a deviceguard.Alert) error {
	if a.Email == "" {
		return fmt.Errorf("notify: no recipient for new-device alert (user %s)", a.UserID)
	}
	return c.deliver(ctx, "new_device_login", a.Email, notification.NewDeviceLoginVars{
		Device:       a.Device,
		CountryName:  a.CountryName,
		IPAddress:    a.IPAddress,
		At:           a.At.UTC().Format("2 Jan 2006 at 15:04 MST"),
		SecureURL:    c.secureURL,
		SupportEmail: c.supportEmail,
	})
}

// NotifyPasskeyAdded sends the "passkey added" alert to to. SecureURL and
// SupportEmail default to the client's own when v leaves them empty.
func (c *Client) NotifyPasskeyAdded(ctx context.Context, to string, v notification.PasskeyAddedVars) error {
	if v.SecureURL == "" {
		v.SecureURL = c.secureURL
	}
	if v.SupportEmail == "" {
		v.SupportEmail = c.supportEmail
	}
	return c.deliver(ctx, "passkey_added", to, v)
}

func (c *Client) deliver(ctx context.Context, key, to string, vars any) error {
	if c == nil || c.send == nil {
		return fmt.Errorf("notify: no notification sender configured, cannot send %q", key)
	}
	if err := c.send(ctx, key, to, vars); err != nil {
		return fmt.Errorf("notify: send %s: %w", key, err)
	}
	return nil
}

// humaniseTTL renders a duration as whole minutes for email copy,
// rounding up so the stated expiry is never later than the real one.
func humaniseTTL(d time.Duration) string {
	mins := max(int((d+time.Minute-1)/time.Minute), 1)
	if mins == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", mins)
}
