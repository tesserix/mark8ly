//go:build integration

package usermfa_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/mark8ly/marketplace-api/internal/auth/signin/usermfa"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// TOTP enrolment over the real user_mfa table: enrol, prove possession,
// disable.
func TestMFAAgainstUserMFA(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "public.user_mfa")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	svc, err := usermfa.NewService(db, "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}

	res, err := svc.Enroll(ctx, "u-1", "owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if on, _ := svc.IsEnabled(ctx, "u-1"); on {
		t.Fatal("enabled before the first code")
	}
	code, err := totp.GenerateCode(res.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Verify(ctx, "u-1", code); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if on, err := svc.IsEnabled(ctx, "u-1"); err != nil || !on {
		t.Fatalf("after verify: %v, %v", on, err)
	}
	if err := svc.Disable(ctx, "u-1"); err != nil {
		t.Fatal(err)
	}
	if on, _ := svc.IsEnabled(ctx, "u-1"); on {
		t.Fatal("still enabled after disable")
	}
}

// A pending TOTP challenge must not be brute-forceable: after
// MaxFailedAttempts wrong codes even the right code is refused until the
// lockout window passes, and a success clears the counter.
func TestMFAVerifyLocksAfterFailedAttempts(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "public.user_mfa")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	svc, err := usermfa.NewService(db, "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Enroll(ctx, "u-lock", "owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	good := func() string {
		c, err := totp.GenerateCode(res.Secret, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	bad := "000000"
	if bad == good() {
		bad = "111111"
	}

	for i := 0; i < usermfa.MaxFailedAttempts; i++ {
		if err := svc.Verify(ctx, "u-lock", bad); !errors.Is(err, usermfa.ErrInvalidCode) {
			t.Fatalf("attempt %d: %v, want ErrInvalidCode", i+1, err)
		}
	}
	if err := svc.Verify(ctx, "u-lock", good()); !errors.Is(err, usermfa.ErrLocked) {
		t.Fatalf("right code while locked: %v, want ErrLocked", err)
	}

	// Window over: the right code works again and resets the counter.
	if _, err := db.ExecContext(ctx, `UPDATE user_mfa SET locked_until = NOW() - INTERVAL '1 second' WHERE user_id = 'u-lock'`); err != nil {
		t.Fatal(err)
	}
	if err := svc.Verify(ctx, "u-lock", good()); err != nil {
		t.Fatalf("after lockout: %v", err)
	}
	for i := 0; i < usermfa.MaxFailedAttempts-1; i++ {
		if err := svc.Verify(ctx, "u-lock", bad); !errors.Is(err, usermfa.ErrInvalidCode) {
			t.Fatalf("post-reset attempt %d: %v, want ErrInvalidCode", i+1, err)
		}
	}
	if err := svc.Verify(ctx, "u-lock", good()); err != nil {
		t.Fatalf("success must reset the counter: %v", err)
	}
}
