package breakglass

import (
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoginRateLimiter_CountsFailuresInWindow(t *testing.T) {
	rl := NewLoginRateLimiter()
	require.Equal(t, 1, rl.recordFailure("ip-a"))
	require.Equal(t, 2, rl.recordFailure("ip-a"))
	require.Equal(t, 3, rl.recordFailure("ip-a"))
	require.Equal(t, 3, rl.count("ip-a"))
}

func TestLoginRateLimiter_SeparateKeysSeparateCounts(t *testing.T) {
	rl := NewLoginRateLimiter()
	rl.recordFailure("ip-a")
	rl.recordFailure("ip-a")
	require.Equal(t, 1, rl.recordFailure("ip-b"))
	require.Equal(t, 2, rl.count("ip-a"))
	require.Equal(t, 1, rl.count("ip-b"))
}

func TestLoginRateLimiter_ResetClearsBucket(t *testing.T) {
	rl := NewLoginRateLimiter()
	rl.recordFailure("ip-a")
	rl.recordFailure("ip-a")
	rl.reset("ip-a")
	require.Equal(t, 0, rl.count("ip-a"))
	require.Equal(t, 1, rl.recordFailure("ip-a"))
}

func TestDegradedLimiterSaturatesFailuresAndRecoversExpiredCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rl := NewLoginRateLimiter()
		ctx := t.Context()
		for i := 0; i < 10000; i++ {
			_, _ = rl.RecordFailure(ctx, LoginKey{IPHash: []byte(strconv.Itoa(i))})
		}
		overflow := LoginKey{IPHash: []byte("overflow")}
		n, err := rl.RecordFailure(ctx, overflow)
		if err != nil {
			t.Fatal(err)
		}
		if n < LoginMaxFailures {
			t.Fatal("capacity exhaustion did not fail closed")
		}
		for i := 0; i < 100; i++ {
			_, _ = rl.RecordFailure(ctx, LoginKey{IPHash: []byte("0")})
		}
		n, err = rl.Count(ctx, LoginKey{IPHash: []byte("0")})
		if err != nil {
			t.Fatal(err)
		}
		if n != LoginMaxFailures {
			t.Fatal("failure history grew after lockout threshold")
		}
		time.Sleep(LoginRateWindow)
		n, err = rl.RecordFailure(ctx, overflow)
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatal("expired identities did not free fallback capacity")
		}
	})
}
