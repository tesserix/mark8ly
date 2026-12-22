package admin

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// flexTime accepts an RFC 3339 timestamp or a plain YYYY-MM-DD date. A
// date means "through the end of that day" (23:59:59 UTC), which is what
// a merchant picking an expiry date expects. The admin gift card form
// sends a date-only value; parsing it as RFC 3339 used to fail (F69).
type flexTime struct{ time.Time }

func (f *flexTime) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		f.Time = time.Time{}
		return nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		f.Time = t
		return nil
	}
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		return fmt.Errorf("expected a date (YYYY-MM-DD) or an RFC 3339 time, got %q", s)
	}
	f.Time = d.Add(24*time.Hour - time.Second)
	return nil
}

// ptr returns nil for a missing or empty value.
func (f *flexTime) ptr() *time.Time {
	if f == nil || f.Time.IsZero() {
		return nil
	}
	t := f.Time
	return &t
}
