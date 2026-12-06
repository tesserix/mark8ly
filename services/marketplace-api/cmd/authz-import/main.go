// Command authz-import copies the direct role tuples out of an OpenFGA
// datastore (v1.8.x Postgres schema: the `store` and `tuple` tables) into
// tenant_members / store_members, for the move to AUTHZ_BACKEND=postgres.
//
// Reads OPENFGA_DATABASE_URL (the openfga database) and writes DATABASE_URL
// (the marketplace database). Only the "mark8ly-platform" store is read.
//
//   - user:<id> <role> tenant:<id> → tenant_members
//   - user:<id> <role> store:<id>  → store_members
//   - tenant:<id> parent store:<id> → skipped: the parent is stores.tenant_id
//
// Email-keyed subjects (user:<email>) are written as-is; Task 9 resolves
// them. Writes are idempotent, so a rerun is safe. Any other tuple shape is
// counted and skipped; a tuple whose role the tables reject fails the run.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mark8ly/marketplace-api/internal/authz/pg"
	platformauthz "github.com/mark8ly/marketplace-api/internal/platform/authz"
)

type counts struct {
	Read, Tenant, Store, Parent, Skipped int
}

func main() {
	src, dst := os.Getenv("OPENFGA_DATABASE_URL"), os.Getenv("DATABASE_URL")
	if src == "" || dst == "" {
		fmt.Fprintln(os.Stderr, "authz-import: OPENFGA_DATABASE_URL and DATABASE_URL are required")
		os.Exit(1)
	}
	srcDB, err := sql.Open("postgres", src)
	if err != nil {
		fail(err)
	}
	defer srcDB.Close()
	dstDB, err := sql.Open("postgres", dst)
	if err != nil {
		fail(err)
	}
	defer dstDB.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	c, err := run(ctx, srcDB, pg.New(dstDB))
	if err != nil {
		fail(err)
	}
	fmt.Printf("authz-import: read %d tuples; wrote %d tenant_members, %d store_members; skipped %d store parents, %d other\n",
		c.Read, c.Tenant, c.Store, c.Parent, c.Skipped)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "authz-import:", err)
	os.Exit(1)
}

func run(ctx context.Context, src *sql.DB, roles *pg.Roles) (counts, error) {
	var c counts
	ids, err := src.QueryContext(ctx,
		`SELECT id FROM store WHERE name = $1 AND deleted_at IS NULL`, platformauthz.FGAStoreName)
	if err != nil {
		return c, fmt.Errorf("find store: %w", err)
	}
	var storeIDs []string
	for ids.Next() {
		var id string
		if err := ids.Scan(&id); err != nil {
			ids.Close()
			return c, fmt.Errorf("find store: %w", err)
		}
		storeIDs = append(storeIDs, id)
	}
	ids.Close()
	if err := ids.Err(); err != nil {
		return c, fmt.Errorf("find store: %w", err)
	}
	if len(storeIDs) != 1 {
		return c, fmt.Errorf("%d live stores named %q, want 1", len(storeIDs), platformauthz.FGAStoreName)
	}

	rows, err := src.QueryContext(ctx,
		`SELECT object_type, object_id, relation, _user FROM tuple WHERE store = $1 ORDER BY ulid`, storeIDs[0])
	if err != nil {
		return c, fmt.Errorf("read tuples: %w", err)
	}
	type tuple struct{ objectType, objectID, relation, user string }
	var tuples []tuple
	for rows.Next() {
		var t tuple
		if err := rows.Scan(&t.objectType, &t.objectID, &t.relation, &t.user); err != nil {
			rows.Close()
			return c, fmt.Errorf("scan tuple: %w", err)
		}
		tuples = append(tuples, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return c, fmt.Errorf("read tuples: %w", err)
	}

	for _, t := range tuples {
		c.Read++
		subject, isUser := strings.CutPrefix(t.user, "user:")
		switch {
		case t.objectType == "store" && t.relation == "parent":
			c.Parent++
		case isUser && (t.objectType == "tenant" || t.objectType == "store"):
			if err := roles.WriteRoleObject(ctx, subject, t.relation, t.objectType, t.objectID); err != nil {
				return c, err
			}
			if t.objectType == "tenant" {
				c.Tenant++
			} else {
				c.Store++
			}
		default:
			// Subject ids stay out of the output; the shape is enough to investigate.
			subjectType, _, _ := strings.Cut(t.user, ":")
			fmt.Fprintf(os.Stderr, "authz-import: skipped %s %s %s\n", subjectType, t.relation, t.objectType)
			c.Skipped++
		}
	}
	return c, nil
}
