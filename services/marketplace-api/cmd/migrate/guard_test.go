package main

import "testing"

func TestCheckMigrationRange(t *testing.T) {
	for _, test := range []struct {
		version uint
		dirty   bool
		allowed bool
	}{
		{206, false, false}, {207, true, false}, {207, false, true},
		{208, false, true}, {209, false, true}, {210, false, false},
	} {
		if err := checkMigrationRange(test.version, test.dirty, 207, 209); (err == nil) != test.allowed {
			t.Errorf("version=%d dirty=%v: %v", test.version, test.dirty, err)
		}
	}
}
