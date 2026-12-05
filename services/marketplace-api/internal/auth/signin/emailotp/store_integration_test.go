//go:build integration

package emailotp_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/auth/signin/emailotp"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// The OTP service over the real user_email_otp table: a code verifies once,
// a wrong one counts an attempt, and the rate limit counts stored rows.
func TestOTPAgainstUserEmailOTP(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "public.user_email_otp")
	db, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	svc, err := emailotp.NewService(emailotp.Config{
		Store:        emailotp.NewPostgresStore(db),
		Pepper:       "integration-pepper-0123",
		MaxPerWindow: 2,
	})
	if err != nil {
		t.Fatal(err)
	}

	ch, err := svc.Request(ctx, "Owner@Example.com", "203.0.113.7")
	if err != nil {
		t.Fatal(err)
	}
	wrong := "000000"
	if ch.Code == wrong {
		wrong = "111111"
	}
	if err := svc.Verify(ctx, "owner@example.com", wrong); !errors.Is(err, emailotp.ErrInvalidCode) {
		t.Fatalf("wrong code: %v", err)
	}
	if err := svc.Verify(ctx, "owner@example.com", ch.Code); err != nil {
		t.Fatalf("right code: %v", err)
	}
	if err := svc.Verify(ctx, "owner@example.com", ch.Code); !errors.Is(err, emailotp.ErrAlreadyUsed) {
		t.Fatalf("replayed code: %v", err)
	}

	if _, err := svc.Request(ctx, "owner@example.com", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Request(ctx, "owner@example.com", ""); !errors.Is(err, emailotp.ErrRateLimited) {
		t.Fatalf("third code in the window: %v, want ErrRateLimited", err)
	}

	var stored int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM user_email_otp WHERE code_hash = convert_to($1, 'UTF8')`, ch.Code).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("plaintext code stored: %d, %v", stored, err)
	}
}
