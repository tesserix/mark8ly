package migrate

import "testing"

func TestCheckVersionAcceptsCurrentAndNewerSchema(t *testing.T) {
	for _, tc := range []struct {
		found, expected uint
		ok              bool
	}{
		{found: 26, expected: 26, ok: true},  // exact
		{found: 27, expected: 26, ok: true},  // migrated ahead of this binary (deploy in progress)
		{found: 25, expected: 26, ok: false}, // binary newer than the schema: refuse
		{found: 0, expected: 1, ok: false},   // empty database
	} {
		err := checkVersion(tc.found, tc.expected)
		if (err == nil) != tc.ok {
			t.Errorf("checkVersion(found=%d, expected=%d) = %v, want ok=%v", tc.found, tc.expected, err, tc.ok)
		}
	}
}
