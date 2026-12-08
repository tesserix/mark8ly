package db

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestPoolLimitRejectsUnboundedAndMalformedExplicitValues(t *testing.T) {
	for _, value := range []string{"0", "-1", "abc", "2.5", "21"} {
		t.Run(value, func(t *testing.T) {
			if _, err := parsePoolLimit(value); err == nil {
				t.Fatalf("accepted unsafe cap %q", value)
			}
		})
	}
	for value, want := range map[string]int{"": 0, "1": 1, "2": 2, "20": 20} {
		got, err := parsePoolLimit(value)
		if err != nil || got != want {
			t.Fatalf("%q: got %d, %v; want %d", value, got, err, want)
		}
	}
}

func TestConfiguredPoolBoundsConcurrentConnections(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated TEST_DATABASE_URL")
	}
	t.Setenv("DB_MAX_OPEN_CONNS", "2")
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := conn.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	first, err := pool.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := pool.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	third, err := pool.Conn(ctx)
	if third != nil {
		_ = third.Close()
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("third connection bypassed cap: %v", err)
	}
	_ = first.Close()
	var value int
	if err := pool.QueryRowContext(t.Context(), "SELECT 1").Scan(&value); err != nil || value != 1 {
		t.Fatalf("pool did not recover after release: %d, %v", value, err)
	}
}
