package storefront

import "testing"

func TestShipsOnlyFromShippitPickup(t *testing.T) {
	kings, sydney := "kings", "sydney"
	g := func(ids ...string) []originGroup {
		out := make([]originGroup, len(ids))
		for i, id := range ids {
			out[i] = originGroup{WarehouseID: id}
		}
		return out
	}
	cases := []struct {
		name   string
		groups []originGroup
		pickup *string
		want   bool
	}{
		{"ships from the pickup", g(kings), &kings, true},
		{"ships from another warehouse", g(sydney), &kings, false},
		{"split across both", g(kings, sydney), &kings, false},
		{"no pickup set", g(kings), nil, false},
	}
	for _, c := range cases {
		if got := shipsOnlyFrom(c.groups, c.pickup); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
