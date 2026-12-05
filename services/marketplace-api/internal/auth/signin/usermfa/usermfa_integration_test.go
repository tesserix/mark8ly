//go:build integration

package usermfa_test

import (
	"context"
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
