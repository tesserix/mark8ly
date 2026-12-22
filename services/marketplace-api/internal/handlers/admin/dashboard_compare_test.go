package admin

import (
	"testing"
	"time"
)

func TestLastMonthToDate(t *testing.T) {
	utc := time.UTC
	for _, c := range []struct {
		now, from, to time.Time
	}{
		// 22 Dec 10:30 compares against 1–22 Nov 10:30.
		{time.Date(2026, 12, 22, 10, 30, 0, 0, utc), time.Date(2026, 11, 1, 0, 0, 0, 0, utc), time.Date(2026, 11, 22, 10, 30, 0, 0, utc)},
		// 31 Mar runs past February's end: clamp to the whole of February.
		{time.Date(2027, 3, 31, 9, 0, 0, 0, utc), time.Date(2027, 2, 1, 0, 0, 0, 0, utc), time.Date(2027, 3, 1, 0, 0, 0, 0, utc)},
		// January compares against December of the previous year.
		{time.Date(2027, 1, 5, 0, 0, 0, 0, utc), time.Date(2026, 12, 1, 0, 0, 0, 0, utc), time.Date(2026, 12, 5, 0, 0, 0, 0, utc)},
	} {
		from, to := lastMonthToDate(c.now)
		if !from.Equal(c.from) || !to.Equal(c.to) {
			t.Errorf("lastMonthToDate(%v) = %v..%v, want %v..%v", c.now, from, to, c.from, c.to)
		}
	}
}

func TestChangePct(t *testing.T) {
	if got := changePct(150, 100); got != 50 {
		t.Errorf("changePct(150, 100) = %v, want 50", got)
	}
	if got := changePct(2530, 0); got != 0 {
		t.Errorf("no baseline must not report a change, got %v", got)
	}
}
