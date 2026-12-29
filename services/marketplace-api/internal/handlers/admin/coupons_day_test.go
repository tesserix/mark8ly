package admin

import (
	"testing"
	"time"
)

// A date from a seller's file means that whole day where the store is, not in UTC.
func TestStoreDayBound(t *testing.T) {
	end, err := storeDayBound("2027-02-28", "Europe/Brussels", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := end.In(time.FixedZone("CET", 3600)).Format("2006-01-02 15:04:05"); got != "2027-02-28 23:59:59" {
		t.Errorf("end in Brussels = %s, want 2027-02-28 23:59:59", got)
	}
	start, err := storeDayBound("2027-02-01", "Asia/Kolkata", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := start.UTC().Format(time.RFC3339); got != "2027-01-31T18:30:00Z" {
		t.Errorf("start = %s, want 2027-01-31T18:30:00Z", got)
	}
	if end, _ := storeDayBound("2027-02-28", "", true); end.UTC().Format(time.RFC3339) != "2027-02-28T23:59:59Z" {
		t.Errorf("no timezone should fall back to UTC, got %s", end.UTC())
	}
	// The day clocks go forward in Brussels is 23 hours long.
	if end, _ := storeDayBound("2027-03-28", "Europe/Brussels", true); end.UTC().Format(time.RFC3339) != "2027-03-28T21:59:59Z" {
		t.Errorf("end on a DST day = %s, want 2027-03-28T21:59:59Z", end.UTC())
	}
	if _, err := storeDayBound("28/02/2027", "UTC", true); err == nil {
		t.Error("a non ISO date must be refused")
	}
}
