package ratelimit

import (
	"strconv"
	"testing"
	"testing/synctest"
	"time"
)

func TestWindowBoundsIdentitiesAndRecoversExpiredCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limit := NewWindow(time.Minute, 2)
		if !limit.Allow("first") || !limit.Allow("first") || limit.Allow("first") {
			t.Fatal("window quota not enforced")
		}
		for i := 1; i < maxBuckets; i++ {
			if !limit.Allow(strconv.Itoa(i)) {
				t.Fatal("early capacity rejection")
			}
		}
		if limit.Allow("overflow") {
			t.Fatal("identity map grew without a bound")
		}
		if limit.Allow("first") {
			t.Fatal("capacity pressure reset an exhausted identity")
		}
		time.Sleep(time.Minute)
		if !limit.Allow("overflow") || !limit.Allow("first") {
			t.Fatal("expired identities did not release capacity")
		}
	})
}
