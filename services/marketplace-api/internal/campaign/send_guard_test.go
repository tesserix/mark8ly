package campaign

import "testing"

func TestSendHealthOverLimit(t *testing.T) {
	cases := []struct {
		name string
		h    SendHealth
		want bool
	}{
		{"nothing sent", SendHealth{}, false},
		{"small sample never pauses", SendHealth{Reached: 99, Complaints: 50, Bounces: 50}, false},
		{"complaints at 0.5% of 100", SendHealth{Reached: 200, Complaints: 1}, false},
		{"complaints over 0.5% of 100+", SendHealth{Reached: 199, Complaints: 1}, true},
		{"complaints 0.1% under 500", SendHealth{Reached: 499, Complaints: 2}, false},
		{"complaints at 0.1% of 500+", SendHealth{Reached: 1000, Complaints: 1}, false},
		{"complaints over 0.1% of 500+", SendHealth{Reached: 1000, Complaints: 2}, true},
		{"bounces at 5%", SendHealth{Reached: 100, Bounces: 5}, false},
		{"bounces over 5%", SendHealth{Reached: 100, Bounces: 6}, true},
		{"healthy large store", SendHealth{Reached: 10000, Complaints: 9, Bounces: 400}, false},
	}
	for _, c := range cases {
		if got := c.h.OverLimit(); got != c.want {
			t.Errorf("%s: OverLimit(%+v) = %v, want %v", c.name, c.h, got, c.want)
		}
	}
}
