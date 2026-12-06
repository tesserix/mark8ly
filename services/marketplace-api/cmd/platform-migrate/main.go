// Command platform-migrate runs the former platform-api's migrations into the "platform"
// schema of the marketplace database. Same subcommands as cmd/migrate:
//
//	platform-migrate up | down [N] | version
//
// DATABASE_URL is the marketplace database (the migration user). The schema is created if
// missing; the migration history lives in platform.platform_api_schema_migrations.
package main

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	platformapi "github.com/mark8ly/marketplace-api/internal/platform"
	"github.com/mark8ly/marketplace-api/internal/platform/pkg/migrate"
	platformserver "github.com/mark8ly/marketplace-api/internal/platform/server"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	_ = godotenv.Load()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fail("DATABASE_URL is required")
	}
	if err := createSchema(dbURL); err != nil {
		fail("create schema: %v", err)
	}
	scoped, err := platformserver.WithSearchPath(dbURL)
	if err != nil {
		fail("%v", err)
	}
	mig, err := migrate.New(platformapi.MigrationsFS, "migrations", scoped)
	if err != nil {
		fail("migrate init: %v", err)
	}

	switch os.Args[1] {
	case "up":
		if err := mig.Up(); err != nil {
			fail("up: %v", err)
		}
		fmt.Println("platform migrations applied")
	case "down":
		n := 1
		if len(os.Args) >= 3 {
			parsed, err := strconv.Atoi(os.Args[2])
			if err != nil || parsed < 1 {
				fail("down: invalid step count %q", os.Args[2])
			}
			n = parsed
		}
		if err := mig.Down(n); err != nil {
			fail("down: %v", err)
		}
		fmt.Printf("rolled back %d platform migration(s)\n", n)
	case "version":
		v, dirty, err := mig.Version()
		if err != nil {
			fail("version: %v", err)
		}
		fmt.Printf("version=%d dirty=%v\n", v, dirty)
	default:
		usage()
		os.Exit(2)
	}
}

func createSchema(dbURL string) error {
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec("CREATE SCHEMA IF NOT EXISTS " + platformserver.Schema)
	return err
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: platform-migrate <up|down [N]|version>")
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
