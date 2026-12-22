package admin

import (
	"encoding/json"
	"testing"
	"time"
)

func TestIssueGiftCardRequest_ExpiresAtAcceptsDateOnly(t *testing.T) {
	var req IssueGiftCardRequest
	// The exact body the admin form sent on dev (F69).
	if err := json.Unmarshal([]byte(`{"initial_balance":"200","currency_code":"INR","expires_at":"2027-12-31"}`), &req); err != nil {
		t.Fatalf("date-only expiry refused: %v", err)
	}
	want := time.Date(2027, 12, 31, 23, 59, 59, 0, time.UTC)
	if got := req.ExpiresAt.ptr(); got == nil || !got.Equal(want) {
		t.Fatalf("expires_at = %v, want %v", got, want)
	}

	req = IssueGiftCardRequest{}
	if err := json.Unmarshal([]byte(`{"expires_at":"2027-06-01T10:00:00+05:30"}`), &req); err != nil {
		t.Fatal(err)
	}
	if got := req.ExpiresAt.ptr(); got == nil || got.UTC().Hour() != 4 {
		t.Fatalf("RFC 3339 not kept: %v", got)
	}

	req = IssueGiftCardRequest{}
	_ = json.Unmarshal([]byte(`{}`), &req)
	if req.ExpiresAt.ptr() != nil {
		t.Fatal("missing expiry must stay nil")
	}
	if err := json.Unmarshal([]byte(`{"expires_at":"31/12/2027"}`), &req); err == nil {
		t.Fatal("garbage date must be refused")
	}
}
