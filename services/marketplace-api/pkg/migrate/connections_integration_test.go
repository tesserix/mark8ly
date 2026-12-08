package migrate_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	marketplaceapi "github.com/mark8ly/marketplace-api"
	platformmigrate "github.com/mark8ly/marketplace-api/internal/platform/pkg/migrate"
	"github.com/mark8ly/marketplace-api/pkg/migrate"
)

type versionReader interface{ Version() (uint, bool, error) }

func TestStartupVersionChecksReleaseConnections(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated TEST_DATABASE_URL")
	}
	observer, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = observer.Close() })
	for name, makeReader := range map[string]func(string) (versionReader, error){
		"marketplace": func(dsn string) (versionReader, error) {
			return migrate.New(marketplaceapi.MigrationsFS, "migrations", dsn)
		},
		"platform": func(dsn string) (versionReader, error) {
			return platformmigrate.New(marketplaceapi.MigrationsFS, "migrations", dsn)
		},
	} {
		t.Run(name, func(t *testing.T) {
			var id [8]byte
			if _, err := rand.Read(id[:]); err != nil {
				t.Fatal(err)
			}
			schema := "migration_release_" + hex.EncodeToString(id[:])
			if _, err := observer.ExecContext(t.Context(), `CREATE SCHEMA "`+schema+`"`); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_, _ = observer.ExecContext(context.Background(), "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE application_name=$1", schema)
				_, _ = observer.ExecContext(context.Background(), `DROP SCHEMA "`+schema+`" CASCADE`)
			})
			u, err := url.Parse(dsn)
			if err != nil {
				t.Fatal(err)
			}
			query := u.Query()
			query.Set("search_path", schema)
			query.Set("application_name", schema)
			u.RawQuery = query.Encode()
			reader, err := makeReader(u.String())
			if err != nil {
				t.Fatal(err)
			}
			for range 3 {
				if _, _, err := reader.Version(); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			ticker := time.NewTicker(10 * time.Millisecond)
			defer ticker.Stop()
			for {
				var active int
				if err := observer.QueryRowContext(ctx, "SELECT count(*) FROM pg_stat_activity WHERE application_name=$1", schema).Scan(&active); err != nil {
					t.Fatal(err)
				}
				if active == 0 {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatalf("startup leaked %d migration connections", active)
				case <-ticker.C:
				}
			}
		})
	}
}
