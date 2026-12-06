package domainvalidate

import (
	"errors"
	"testing"
)

func TestDevelopmentHostsAreReserved(t *testing.T) {
	if err := checkNotReserved("shop.dev.mark8ly.com"); !errors.Is(err, ErrInvalidDomain) {
		t.Fatalf("shop.dev.mark8ly.com: got %v, want ErrInvalidDomain", err)
	}
}
