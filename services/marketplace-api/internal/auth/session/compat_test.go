package session

import (
	"net/http/httptest"
	"testing"
	"time"
)

// authBFFCookie was produced by services/auth-bff/internal/session's
// EncodeSession with authBFFCompatKey (a test-only key) for the session
// below. Both services read and write the same cookie while sign-in moves
// across, so this one must decrypt to exactly what auth-bff encoded.
const (
	authBFFCompatKey = "auth-bff-compat-fixture-key-32b!"
	authBFFCookie    = "1NgbGhreXLbV9jKyf70LfelGB6pC6kF1oevXrCjDRtAynOPRB9EOJmu5Vl2125PGbQ62DyGDWe2DiFJE4yULb08BYDPMWwUzKKDQ6obry7KpX21wkQwcIha-Wl1zkmNcdEZ6TzbtC88bRDGErTPHphcyZn1F5yDvQPGL8KpqVXQINRn3JoE_Tenn9C_JUZyq0ESRM8nKb30y8sVHO2ObVT0XjlkjazRfkPqFw66aqi_JlwqYV2IRvgVUv3AorXx0pzDXlePZcb43FOmv6F0mwWNrZMzRbgcM8n7IIaCY9rlUPbdl0eRTWeEIqNzT_6bPfdYZCdHUx1EWGSUv4iR2U487iZADuju546iKzfEZSuNCoXMz-rmQiPx5HpA"
)

func TestCookieRoundTripsWithAuthBFFFormat(t *testing.T) {
	m, err := NewManager(Config{CookieName: "m8_session", EncryptKey: authBFFCompatKey})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Cookie", "m8_session="+authBFFCookie)
	got, err := m.Read(req)
	if err != nil || got == nil {
		t.Fatalf("Read auth-bff cookie: %v, %v", got, err)
	}
	want := Session{
		UID:         "8c1d6f2e-4b7a-4e7b-9a51-2f3c9d0e1a77",
		Email:       "owner@example.com",
		TenantID:    "0f9e8d7c-6b5a-4c3d-8e2f-1a0b9c8d7e6f",
		StoreID:     "5a4b3c2d-1e0f-4a9b-8c7d-6e5f4a3b2c1d",
		IssuedAt:    time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
		ExpiresAt:   time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC),
		AuthContext: "staff",
	}
	if !got.IssuedAt.Equal(want.IssuedAt) || !got.ExpiresAt.Equal(want.ExpiresAt) {
		t.Fatalf("times = %v, %v", got.IssuedAt, got.ExpiresAt)
	}
	got.IssuedAt, got.ExpiresAt = want.IssuedAt, want.ExpiresAt
	if *got != want {
		t.Fatalf("decoded %+v, want %+v", *got, want)
	}

	// And back: what this side encodes, the same decoder reads (auth-bff's
	// decoder is this code, byte for byte).
	v, err := m.EncodeSession(want)
	if err != nil {
		t.Fatal(err)
	}
	again, err := m.decode(v)
	if err != nil || again.UID != want.UID || again.AuthContext != want.AuthContext {
		t.Fatalf("re-encode round trip: %+v, %v", again, err)
	}
}
