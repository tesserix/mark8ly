//go:build integration

package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/authz/pg"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// The OpenFGA v1.8.2 Postgres tables this command reads, as its migrations
// create them, in a scratch schema of the test database.
const fixtureSchema = "authz_import_fixture"

const fixtureDDL = `
CREATE SCHEMA ` + fixtureSchema + `;
CREATE TABLE ` + fixtureSchema + `.store (
    id text PRIMARY KEY, name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz, deleted_at timestamptz);
CREATE TABLE ` + fixtureSchema + `.tuple (
    store text NOT NULL, object_type text NOT NULL, object_id text NOT NULL, relation text NOT NULL,
    _user text NOT NULL, user_type text NOT NULL, ulid text NOT NULL UNIQUE,
    inserted_at timestamptz NOT NULL DEFAULT now(), condition_name text, condition_context bytea,
    PRIMARY KEY (store, object_type, object_id, relation, _user));`

func TestImportDevTuples(t *testing.T) {
	ctx := context.Background()
	gdb := testdb.NewDB(t, "tenant_members", "store_members")
	dst, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	src := openFixture(t)

	const live, other = "01JLIVESTORE", "01JOTHERSTORE"
	mustExec(t, src, `INSERT INTO store (id, name) VALUES ($1, 'mark8ly-platform'), ($2, 'some-other-store')`, live, other)
	mustExec(t, src, `INSERT INTO store (id, name, deleted_at) VALUES ('01JDELETED', 'mark8ly-platform', now())`)

	// The dev shape: one owner and one store parent per onboarded tenant
	// (seven of them, owners keyed by IdP subject), one owner keyed by email,
	// plus a tenant admin, a cashier and a store manager. 19 tuples.
	n := 0
	add := func(store, objType, objID, rel, user string) {
		n++
		userType := "user"
		mustExec(t, src, `INSERT INTO tuple (store, object_type, object_id, relation, _user, user_type, ulid)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, store, objType, objID, rel, user, userType, fmt.Sprintf("U%03d", n))
	}
	var tenants []string
	for i := range 8 {
		tid, sid := uuid.NewString(), uuid.NewString()
		tenants = append(tenants, tid)
		owner := fmt.Sprintf("user:3%017d", i)
		if i == 7 {
			owner = "user:merchant@example.com"
		}
		add(live, "tenant", tid, "owner", owner)
		add(live, "store", sid, "parent", "tenant:"+tid)
	}
	add(live, "tenant", tenants[0], "admin", "user:300000000000000100")
	add(live, "tenant", tenants[0], "cashier", "user:300000000000000101")
	managedStore := uuid.NewString()
	add(live, "store", managedStore, "manager", "user:300000000000000102")
	// Another OpenFGA store's tuple must be left alone.
	add(other, "tenant", uuid.NewString(), "owner", "user:not-ours")

	want := counts{Read: 19, Tenant: 10, Store: 1, Parent: 8}
	for i := range 2 { // the second run proves it is idempotent
		got, err := run(ctx, src, pg.New(dst))
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if got != want {
			t.Fatalf("run %d: counts = %+v, want %+v", i, got, want)
		}
	}

	var tenantRows, storeRows int
	if err := dst.QueryRow(`SELECT count(*) FROM tenant_members`).Scan(&tenantRows); err != nil {
		t.Fatal(err)
	}
	if err := dst.QueryRow(`SELECT count(*) FROM store_members`).Scan(&storeRows); err != nil {
		t.Fatal(err)
	}
	if tenantRows != 10 || storeRows != 1 {
		t.Errorf("rows: tenant_members=%d store_members=%d, want 10 and 1", tenantRows, storeRows)
	}

	roles := pg.New(dst)
	for _, c := range []struct{ user, rel, tenant string }{
		{"300000000000000000", "owner", tenants[0]},
		{"merchant@example.com", "owner", tenants[7]}, // email subject kept as-is
		{"300000000000000100", "admin", tenants[0]},
		{"300000000000000101", "cashier", tenants[0]},
	} {
		if ok, err := roles.Check(ctx, c.user, c.rel, c.tenant); !ok || err != nil {
			t.Errorf("Check(%s %s) = %v, %v; want true", c.user, c.rel, ok, err)
		}
	}
	if ok, err := roles.CheckObject(ctx, "300000000000000102", "manager", "store", managedStore); !ok || err != nil {
		t.Errorf("store manager not imported: %v, %v", ok, err)
	}
	if got, _ := roles.ListMemberTenants(ctx, "not-ours"); len(got) != 0 {
		t.Errorf("tuple from another OpenFGA store was imported: %v", got)
	}
}

func openFixture(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	mustExec(t, admin, `DROP SCHEMA IF EXISTS `+fixtureSchema+` CASCADE`)
	mustExec(t, admin, fixtureDDL)
	t.Cleanup(func() { mustExec(t, admin, `DROP SCHEMA IF EXISTS `+fixtureSchema+` CASCADE`) })

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", fixtureSchema)
	u.RawQuery = q.Encode()
	src, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { src.Close() })
	return src
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}
