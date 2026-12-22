package admin

import "testing"

func TestDelhiveryOrderRef_NewIDPerAttempt(t *testing.T) {
	id := "288daaf7-0162-471a-80d8-68dd7fb6ef5a"
	cases := map[int]string{0: id, 1: id + "-2", 2: id + "-3"}
	for prior, want := range cases {
		if got := delhiveryOrderRef(id, prior); got != want {
			t.Errorf("prior %d: got %q, want %q", prior, got, want)
		}
	}
}
