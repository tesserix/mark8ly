// Package migrate wraps golang-migrate for use by both the server binary
// (AssertVersion on startup) and the migrate binary (Up/Down/Version).
package migrate

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	_ "github.com/golang-migrate/migrate/v4/database/postgres"
)

// migrationsTable is the per-service schema_migrations table name.
// marketplace-api owns the `marketplace_db` database on the shared
// Cloud SQL instance, and the migrations table below is scoped to this
// service so platform-api's migration state cannot clobber it (and
// vice-versa) if the databases are ever consolidated.
const migrationsTable = "marketplace_db_schema_migrations"

// withMigrationsTable appends the x-migrations-table query parameter to a
// libpq-style URL so the postgres driver writes its bookkeeping to the
// service-specific table instead of the default `schema_migrations`.
func withMigrationsTable(dbURL string) (string, error) {
	u, err := url.Parse(dbURL)
	if err != nil {
		return "", fmt.Errorf("migrate: parse db url: %w", err)
	}
	q := u.Query()
	q.Set("x-migrations-table", migrationsTable)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Migrator runs migrations from an embedded filesystem against a Postgres URL.
type Migrator struct {
	migrationsFS fs.FS
	dbURL        string
}

// New constructs a Migrator from an embed.FS rooted at the migrations directory.
func New(migrationsFS embed.FS, subdir, dbURL string) (*Migrator, error) {
	sub, err := fs.Sub(migrationsFS, subdir)
	if err != nil {
		return nil, fmt.Errorf("migrate: sub fs: %w", err)
	}
	return &Migrator{migrationsFS: sub, dbURL: dbURL}, nil
}

func (m *Migrator) instance() (*migrate.Migrate, error) {
	src, err := iofs.New(m.migrationsFS, ".")
	if err != nil {
		return nil, fmt.Errorf("migrate: iofs source: %w", err)
	}
	dbURL, err := withMigrationsTable(m.dbURL)
	if err != nil {
		return nil, err
	}
	mig, err := migrate.NewWithSourceInstance("iofs", src, dbURL)
	if err != nil {
		return nil, fmt.Errorf("migrate: new instance: %w", err)
	}
	return mig, nil
}

// Up applies all pending migrations.
func (m *Migrator) Up() error {
	mig, err := m.instance()
	if err != nil {
		return err
	}
	defer func() { _, _ = mig.Close() }()
	if err := mig.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate: up: %w", err)
	}
	return nil
}

// Down rolls back N migrations.
func (m *Migrator) Down(n int) error {
	mig, err := m.instance()
	if err != nil {
		return err
	}
	defer func() { _, _ = mig.Close() }()
	if err := mig.Steps(-n); err != nil {
		return fmt.Errorf("migrate: down %d: %w", n, err)
	}
	return nil
}

// Version returns the current schema version. dirty=true means a migration
// failed mid-way and the DB is in an inconsistent state.
func (m *Migrator) Version() (version uint, dirty bool, err error) {
	mig, err := m.instance()
	if err != nil {
		return 0, false, err
	}
	defer func() { _, _ = mig.Close() }()
	v, d, vErr := mig.Version()
	if vErr != nil && !errors.Is(vErr, migrate.ErrNilVersion) {
		return 0, false, vErr
	}
	return v, d, nil
}

// AssertVersion fails if the DB schema is older than this binary expects, or dirty.
// A newer schema is accepted: migrations run before a deploy and are additive
// (docs/migrations.md), so the code still serving during the rollout keeps working.
// Called on startup so the API never runs against a schema it predates.
func (m *Migrator) AssertVersion(expected uint) error {
	v, dirty, err := m.Version()
	if err != nil {
		return fmt.Errorf("migrate: assert version: %w", err)
	}
	if dirty {
		return fmt.Errorf("migrate: schema is dirty at version %d — manual intervention required", v)
	}
	return checkVersion(v, expected)
}

// checkVersion is AssertVersion's rule, separate so it is testable without a database.
func checkVersion(found, expected uint) error {
	if found < expected {
		return fmt.Errorf("migrate: schema version %d expected, found %d — run migrations", expected, found)
	}
	return nil
}
