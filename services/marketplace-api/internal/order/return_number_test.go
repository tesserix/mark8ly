package order

import (
	"testing"
	"time"
)

func TestFormatReturnNumber_SinglePrefix(t *testing.T) {
	got := FormatReturnNumber(StorePrefix("india-store"), time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), 1)
	if got != "R-IND-261222-00001" {
		t.Errorf("got %q", got)
	}
}
