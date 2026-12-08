package campaign

import (
	"testing"

	"github.com/google/uuid"
)

func TestUnsubscribeToken(t *testing.T) {
	s := NewUnsubscribeSigner("k1")
	id := uuid.New()
	tok := s.Token(id)

	got, err := s.Verify(tok)
	if err != nil || got != id {
		t.Fatalf("verify own token: %v %v", got, err)
	}
	if _, err := NewUnsubscribeSigner("k2").Verify(tok); err == nil {
		t.Fatal("token verified under a different key")
	}
	tampered := []byte(tok)
	tampered[3] ^= 1
	if _, err := s.Verify(string(tampered)); err == nil {
		t.Fatal("tampered token verified")
	}
	for _, bad := range []string{"", "x", "!!!"} {
		if _, err := s.Verify(bad); err == nil {
			t.Fatalf("garbage %q verified", bad)
		}
	}
	page, one := UnsubscribeURLs("https://shop.mark8ly.com/", tok)
	if page != "https://shop.mark8ly.com/unsubscribe?t="+tok || one != "https://shop.mark8ly.com/api/unsubscribe?t="+tok {
		t.Fatalf("urls: %s %s", page, one)
	}
}
