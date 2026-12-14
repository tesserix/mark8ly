package passkey

import (
	"context"
	"errors"
	"testing"
)

const fixtureFP = "FA:C6:17:45:DC:09:03:78:6F:B9:ED:E6:2A:96:2B:39:9F:73:48:F0:BB:6F:89:9B:83:32:66:75:91:03:3B:9C"

func TestAllowedWebOrigin(t *testing.T) {
	for origin, want := range map[string]bool{
		"https://admin.mark8ly.com":                                        true,
		"https://the-bondi-store-admin.mark8ly.com":                        true,
		"https://mark8ly.com":                                              false,
		"android:apk-key-hash:-sYXRdwJA3hvue3mKpYrOZ9zSPC7b4mbgzJmdZEDO5w": false,
		"https://evil.example":                                             false,
		"":                                                                 false,
	} {
		if got := AllowedWebOrigin("mark8ly.com", origin); got != want {
			t.Errorf("AllowedWebOrigin(%q) = %v, want %v", origin, got, want)
		}
	}
	if AllowedWebOrigin("", "https://admin.") {
		t.Error("empty rpID must allow nothing")
	}
}

func TestAllowedOrigin(t *testing.T) {
	android := []string{fixtureFP}
	for _, tc := range []struct {
		origin string
		want   bool
	}{
		{"https://admin.mark8ly.com", true},
		{"https://the-bondi-store-admin.mark8ly.com", true},
		{"https://mark8ly.com", true},
		{"android:apk-key-hash:-sYXRdwJA3hvue3mKpYrOZ9zSPC7b4mbgzJmdZEDO5w", true},
		{"http://admin.mark8ly.com", false},
		{"https://evil-admin.mark8ly.com.attacker.com", false},
		{"https://admin.mark8ly.co", false},
		{"https://-admin.mark8ly.com", false},
		{"https://admin.dev.mark8ly.com", false},
		{"https://admin.example.com", false},
		{"https://a.b-admin.mark8ly.com", false},
		{"https://admin.mark8ly.com/", false},
		{"android:apk-key-hash:AAAA", false},
		{"", false},
	} {
		if got := AllowedOrigin("mark8ly.com", tc.origin, android); got != tc.want {
			t.Errorf("AllowedOrigin(%q) = %v, want %v", tc.origin, got, tc.want)
		}
	}
	if AllowedOrigin("", "https://admin.", nil) {
		t.Error("empty rpID must allow nothing")
	}
	if !AllowedOrigin("dev.mark8ly.com", "https://admin.dev.mark8ly.com", nil) {
		t.Error("dev stage admin origin refused")
	}
}

func TestBeginRefusesForeignOrigin(t *testing.T) {
	c := NewCeremonies(nil, "mark8ly.com", nil)
	if _, _, err := c.BeginLogin(context.Background(), "https://admin.example.com"); !errors.Is(err, ErrOriginNotAllowed) {
		t.Fatalf("BeginLogin err = %v, want ErrOriginNotAllowed", err)
	}
	if _, _, err := c.BeginRegister(context.Background(), "https://evil.com", User{ID: "u"}, nil); !errors.Is(err, ErrOriginNotAllowed) {
		t.Fatalf("BeginRegister err = %v, want ErrOriginNotAllowed", err)
	}
}

func TestNativeOrigin(t *testing.T) {
	android := []string{"not-hex", fixtureFP}
	for _, tc := range []struct {
		rpID, platform string
		certs          []string
		want           string
		ok             bool
	}{
		{"mark8ly.com", "ios", android, "https://mark8ly.com", true},
		{"mark8ly.com", "android", android, "android:apk-key-hash:-sYXRdwJA3hvue3mKpYrOZ9zSPC7b4mbgzJmdZEDO5w", true},
		{"mark8ly.com", "android", nil, "", false},
		{"mark8ly.com", "web", android, "", false},
		{"mark8ly.com", "", android, "", false},
		{"", "ios", android, "", false},
	} {
		got, ok := NativeOrigin(tc.rpID, tc.platform, tc.certs)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NativeOrigin(%q, %q) = %q, %v; want %q, %v", tc.rpID, tc.platform, got, ok, tc.want, tc.ok)
		}
		if ok && !AllowedOrigin(tc.rpID, got, tc.certs) {
			t.Errorf("NativeOrigin(%q) = %q, which AllowedOrigin refuses", tc.platform, got)
		}
	}
}
