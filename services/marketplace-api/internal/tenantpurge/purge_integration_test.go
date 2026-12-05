//go:build integration

// This file requires TEST_DATABASE_URL pointed at a real Postgres with all
// migrations applied (see pkg/testdb doc comment and `make dev` / `make
// test-int`). In this environment no such database is reachable, so this
// file is verified to COMPILE (`GOWORK=off go vet -tags=integration ./...`)
// but every test in it SKIPS at runtime via testdb.NewDB -> openOrSkip.
//
// The seed below covers a representative table from every ordering group in
// purgePlan (financial leaves, order children, product/review subtree,
// vendors, tenant-only tables not reachable by the stores CASCADE, and a
// stores-CASCADE-swept config table) rather than literally all ~90 domain
// tables — extend seedTenant as new groups are added to purgePlan.
package tenantpurge_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/tenantpurge"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// seededTenant holds the ids used to seed one tenant's worth of rows across
// every purgePlan group, so assertions can address them by name.
type seededTenant struct {
	tenantID  string
	storeID   string
	orderID   string
	returnID  string
	productID string
	reviewID  string
	vendorID  string
}

// domainTablesToCleanup lists every table this test writes to, in
// child-before-parent order, for testdb.NewDB's post-test TRUNCATE CASCADE.
var domainTablesToCleanup = []string{
	// group 1 — financial leaves
	"refund_transactions", "coupon_usage", "payment_transactions", "shipments",
	// group 2 — order children -> orders. order_item_personalisations
	// before order_items: it cascades from there, and listing it
	// explicitly keeps the cleanup honest if that FK ever changes (#980).
	"order_item_personalisations",
	"order_items", "returns", "orders", "abandoned_carts",
	// group 3 — product/review subtree. The artwork tables cascade from
	// stores and products respectively; named here for the same reason.
	"personalisation_uploads", "product_personalisation_fields",
	"reviews", "wishlists", "products", "categories",
	// group 4 — vendors
	"vendors",
	// group 5 — tenant-only, not reached by stores CASCADE
	"warehouses", "notifications", "pages", "customer_loyalties", "referrals",
	// group 6 — stores (CASCADEs coupons, campaigns, customer_profiles, ...)
	"coupons", "stores",
	// global tables touched by the test (seeded, must survive)
	"fx_rates",
}

// seedStore inserts one store row for tenantID and returns its id. Extracted
// so every fixture in this file creates stores through one place — migration
// 000058 declares storefront_customer_portal_secret CHAR(64) NOT NULL with
// no DEFAULT, so a naive `INSERT INTO stores` written elsewhere fails; this
// is the one INSERT that gets the encode(gen_random_bytes(32), 'hex')
// workaround right, and seedPurgeFixture reuses it rather than duplicating
// it.
func seedStore(t *testing.T, db *gorm.DB, tenantID string) string {
	t.Helper()
	storeID := uuid.NewString()
	if err := db.Exec(`INSERT INTO stores (id, tenant_id, slug, name, country_code, currency_code, timezone, status, storefront_customer_portal_secret)
	      VALUES (?, ?, ?, 'Seed Store', 'US', 'USD', 'UTC', 'active', encode(gen_random_bytes(32), 'hex'))`,
		storeID, tenantID, "seed-store-"+storeID[:8]).Error; err != nil {
		t.Fatalf("seedStore: %v", err)
	}
	return storeID
}

func seedTenant(t *testing.T, db *gorm.DB, tenantID string) seededTenant {
	t.Helper()

	s := seededTenant{
		tenantID:  tenantID,
		orderID:   uuid.NewString(),
		returnID:  uuid.NewString(),
		productID: uuid.NewString(),
		reviewID:  uuid.NewString(),
		vendorID:  uuid.NewString(),
	}
	s.storeID = seedStore(t, db, s.tenantID)

	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatalf("seed: %s: %v", sql, err)
		}
	}

	// group 6 — CASCADE-swept config table (proves stores CASCADE reaches it)
	exec(`INSERT INTO coupons (id, tenant_id, store_id, code, title, type, value, per_customer, target_type, stackable, status)
	      VALUES (?, ?, ?, ?, 'Seed Coupon', 'fixed_amount', 10, 1, 'all', false, 'active')`,
		uuid.NewString(), s.tenantID, s.storeID, "SEED"+s.storeID[:6])

	// group 4 — vendors (tenant_id only, no store_id/FK to stores)
	exec(`INSERT INTO vendors (id, tenant_id, name, slug, status, is_self)
	      VALUES (?, ?, 'Seed Vendor', ?, 'active', true)`,
		s.vendorID, s.tenantID, "seed-vendor-"+s.vendorID[:8])

	// group 3 — product/review subtree
	exec(`INSERT INTO products (id, tenant_id, store_id, handle, title, status, vendor_id, tags)
	      VALUES (?, ?, ?, ?, 'Seed Product', 'draft', ?, '{}')`,
		s.productID, s.tenantID, s.storeID, "seed-product-"+s.productID[:8], s.vendorID)
	exec(`INSERT INTO categories (id, tenant_id, store_id, name, slug)
	      VALUES (?, ?, ?, 'Seed Category', ?)`,
		uuid.NewString(), s.tenantID, s.storeID, "seed-category-"+s.tenantID[:8])
	exec(`INSERT INTO reviews (id, tenant_id, store_id, product_id, customer_name, customer_email, rating, content, status)
	      VALUES (?, ?, ?, ?, 'Seed Customer', 'seed@example.com', 5, 'Great!', 'published')`,
		s.reviewID, s.tenantID, s.storeID, s.productID)
	// wishlists.customer_id requires a customer_profiles row; omitted here to
	// keep the seed focused on the tables actually asserted on below (see
	// domainTablesToCleanup) — extend if wishlists purging needs coverage.

	// group 2 — order children -> orders
	exec(`INSERT INTO orders (id, tenant_id, store_id, order_number, idempotency_key, customer_email, subtotal, grand_total, currency_code)
	      VALUES (?, ?, ?, ?, ?, 'buyer@example.com', 100, 100, 'USD')`,
		s.orderID, s.tenantID, s.storeID, "SEED-"+s.orderID[:8], "idem-"+s.orderID)
	exec(`INSERT INTO order_items (id, order_id, title_snapshot, sku_snapshot, unit_price, quantity, line_total, currency_code)
	      VALUES (?, ?, 'Seed Item', 'SEED-SKU', 100, 1, 100, 'USD')`,
		uuid.NewString(), s.orderID)
	exec(`INSERT INTO returns (id, tenant_id, store_id, order_id, return_number, currency_code)
	      VALUES (?, ?, ?, ?, ?, 'USD')`,
		s.returnID, s.tenantID, s.storeID, s.orderID, "SEED-R-"+s.returnID[:8])
	exec(`INSERT INTO abandoned_carts (id, tenant_id, store_id, cart_session_id, item_count, subtotal, currency_code, items_snapshot, last_active_at)
	      VALUES (?, ?, ?, ?, 1, 50, 'USD', '[]'::jsonb, now())`,
		uuid.NewString(), s.tenantID, s.storeID, "sess-"+s.tenantID[:8])

	// group 1 — financial leaves
	exec(`INSERT INTO payment_transactions (id, tenant_id, store_id, order_id, provider, amount, currency_code, status)
	      VALUES (?, ?, ?, ?, 'stripe', 100, 'USD', 'succeeded')`,
		uuid.NewString(), s.tenantID, s.storeID, s.orderID)
	exec(`INSERT INTO shipments (id, tenant_id, store_id, order_id, carrier, ship_from, ship_to, currency_code)
	      VALUES (?, ?, ?, ?, 'shipengine', '{}'::jsonb, '{}'::jsonb, 'USD')`,
		uuid.NewString(), s.tenantID, s.storeID, s.orderID)
	exec(`INSERT INTO coupon_usage (id, tenant_id, coupon_id, order_id, customer_email, discount_amount, currency_code)
	      SELECT ?, ?, id, ?, 'buyer@example.com', 10, 'USD' FROM coupons WHERE tenant_id = ? LIMIT 1`,
		uuid.NewString(), s.tenantID, s.orderID, s.tenantID)

	// group 5 — tenant-only, no FK to stores at all
	exec(`INSERT INTO warehouses (id, tenant_id, store_id, name)
	      VALUES (?, ?, ?, 'Seed Warehouse')`,
		uuid.NewString(), s.tenantID, s.storeID)
	exec(`INSERT INTO notifications (id, tenant_id, store_id, type, title)
	      VALUES (?, ?, ?, 'new_order', 'Seed Notification')`,
		uuid.NewString(), s.tenantID, s.storeID)
	exec(`INSERT INTO pages (id, tenant_id, store_id, slug, title)
	      VALUES (?, ?, ?, ?, 'Seed Page')`,
		uuid.NewString(), s.tenantID, s.storeID, "seed-page-"+s.tenantID[:8])
	custLoyaltyID := uuid.NewString()
	exec(`INSERT INTO customer_loyalties (id, tenant_id, store_id, customer_email, referral_code)
	      VALUES (?, ?, ?, 'loyal@example.com', ?)`,
		custLoyaltyID, s.tenantID, s.storeID, "REF-"+custLoyaltyID[:8])

	return s
}

// seedPurgeFixture seeds a brand-new tenant with EXACTLY the requested
// per-table row counts and nothing else, so a caller can assert on precise
// row counts (not just presence) and on TotalRows as their sum.
//
// The tenant's rows reference its OWN store (via seedStore) — this must be
// the tenant's own store, not a foreign one, because storeIDs is passed
// straight through to Purge exactly as the production caller
// (internal/handlers/internalsvc/tenant_purge.go, fed by platform-api's
// teardown snapshot of the tenant's own stores) would supply it. Four
// storeScoped steps in purgePlan (csv_import_jobs, promo_redemptions,
// campaign_email_budget, store_transactional_counter) have NO tenant_id
// column at all — store_id is their only scoping — so handing Purge a
// foreign tenant's store id there would be a fixture-only "safe" case that
// silently permits an unsafe call shape everywhere else. The store row
// itself is therefore always counted as part of the fixture's own total —
// see the "stores" entries added to TotalRows at each call site below.
//
// Supported keys: "products", "orders", "reviews" (reviews requires
// "products" > 0 to have a product to attach to — seedPurgeFixture fails
// fast if that's violated).
func seedPurgeFixture(t *testing.T, db *gorm.DB, counts map[string]int) (string, []string) {
	t.Helper()

	tenantID := uuid.NewString()
	storeID := seedStore(t, db, tenantID) // the tenant's OWN store — matches how Purge is actually called in production

	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatalf("seedPurgeFixture: %s: %v", sql, err)
		}
	}

	var productIDs []string
	for i := 0; i < counts["products"]; i++ {
		id := uuid.NewString()
		// vendor_id is NOT NULL (migration 000028) but carries no enforced
		// FK to vendors(id) (see purge.go's package doc comment) — a fresh
		// UUID satisfies the constraint without needing a vendors row.
		exec(`INSERT INTO products (id, tenant_id, store_id, handle, title, status, vendor_id, tags)
		      VALUES (?, ?, ?, ?, 'Seed Product', 'draft', ?, '{}')`,
			id, tenantID, storeID, fmt.Sprintf("seed-product-%d-%s", i, id[:8]), uuid.NewString())
		productIDs = append(productIDs, id)
	}

	for i := 0; i < counts["orders"]; i++ {
		id := uuid.NewString()
		exec(`INSERT INTO orders (id, tenant_id, store_id, order_number, idempotency_key, customer_email, subtotal, grand_total, currency_code)
		      VALUES (?, ?, ?, ?, ?, 'buyer@example.com', 100, 100, 'USD')`,
			id, tenantID, storeID, fmt.Sprintf("SEED-%d-%s", i, id[:8]), "idem-"+id)
	}

	if n := counts["reviews"]; n > 0 {
		if len(productIDs) == 0 {
			t.Fatalf("seedPurgeFixture: reviews requested (%d) but no products seeded to attach them to", n)
		}
		for i := 0; i < n; i++ {
			id := uuid.NewString()
			exec(`INSERT INTO reviews (id, tenant_id, store_id, product_id, customer_name, customer_email, rating, content, status)
			      VALUES (?, ?, ?, ?, 'Seed Customer', ?, 5, 'Great!', 'published')`,
				id, tenantID, storeID, productIDs[0], fmt.Sprintf("seed-review-%d-%s@example.com", i, id[:8]))
		}
	}

	return tenantID, []string{storeID}
}

func countRows(t *testing.T, db *gorm.DB, table, whereCol, id string) int64 {
	t.Helper()
	var n int64
	if err := db.Raw("SELECT count(*) FROM "+table+" WHERE "+whereCol+" = ?", id).Scan(&n).Error; err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func TestIntegration_Purge_DeletesTenantLeavesGlobalAndOtherTenantIntact(t *testing.T) {
	db := testdb.NewDB(t, domainTablesToCleanup...)
	ctx := context.Background()

	// Ensure at least one row exists in a global table so we can assert it
	// survives the purge untouched.
	//
	// XTS is the ISO 4217 code officially reserved for testing purposes
	// (no real currency will ever use it), and fx_rates.currency is
	// character(3), so it must stay exactly 3 characters — do not swap
	// this for 'USD' or any other real code, that would risk colliding
	// with a currency another test cares about.
	if err := db.Exec(`INSERT INTO fx_rates (currency, usd_mid_rate, source) VALUES ('XTS', 1.0, 'test') ON CONFLICT (currency) DO NOTHING`).Error; err != nil {
		t.Fatalf("seed fx_rates: %v", err)
	}

	tenant1 := seedTenant(t, db, uuid.NewString())
	tenant2 := seedTenant(t, db, uuid.NewString())

	if _, err := tenantpurge.Purge(ctx, db, tenant1.tenantID, []string{tenant1.storeID}); err != nil {
		t.Fatalf("Purge tenant1: %v", err)
	}

	// tenant1 rows are gone across every seeded domain table.
	for _, table := range []string{"stores", "vendors", "products", "categories", "reviews", "orders",
		"returns", "abandoned_carts", "payment_transactions", "shipments", "coupon_usage", "coupons",
		"warehouses", "notifications", "pages", "customer_loyalties"} {
		if n := countRows(t, db, table, "tenant_id", tenant1.tenantID); n != 0 {
			t.Errorf("expected 0 rows in %s for purged tenant1, got %d", table, n)
		}
	}
	if n := countRows(t, db, "order_items", "order_id", tenant1.orderID); n != 0 {
		t.Errorf("expected 0 order_items for purged tenant1's order, got %d", n)
	}

	// global table untouched.
	var fxCount int64
	if err := db.Raw(`SELECT count(*) FROM fx_rates WHERE currency = 'XTS'`).Scan(&fxCount).Error; err != nil {
		t.Fatalf("count fx_rates: %v", err)
	}
	if fxCount != 1 {
		t.Errorf("expected the seeded global fx_rates row to survive, got count=%d", fxCount)
	}

	// tenant2's rows are fully intact.
	for _, table := range []string{"stores", "vendors", "products", "categories", "reviews", "orders",
		"returns", "abandoned_carts", "payment_transactions", "shipments", "coupons",
		"warehouses", "notifications", "pages", "customer_loyalties"} {
		if n := countRows(t, db, table, "tenant_id", tenant2.tenantID); n == 0 {
			t.Errorf("expected tenant2's rows in %s to remain, got 0", table)
		}
	}

	// idempotent: purging an already-purged tenant is a nil-error no-op.
	if _, err := tenantpurge.Purge(ctx, db, tenant1.tenantID, []string{tenant1.storeID}); err != nil {
		t.Fatalf("second Purge (idempotency check) returned error: %v", err)
	}
	if n := countRows(t, db, "stores", "tenant_id", tenant1.tenantID); n != 0 {
		t.Errorf("expected tenant1 to still have 0 stores after the idempotent re-run, got %d", n)
	}
}

// Row counts are VALUES, not presence. A report assembled by map lookup
// returns a fabricated 0 for a missing key, and a test asserting the key
// exists passes on it — so every seeded table gets a DISTINCT non-zero
// count and the numbers are asserted.
func TestPurge_ReportsPerTableRowCounts(t *testing.T) {
	db := testdb.NewDB(t)
	tenantID, storeIDs := seedPurgeFixture(t, db, map[string]int{
		"products": 3,
		"orders":   5,
		"reviews":  2,
	})

	rep, err := tenantpurge.Purge(context.Background(), db, tenantID, storeIDs)
	require.NoError(t, err)

	got := map[string]int64{}
	for _, tr := range rep.Tables {
		got[tr.Table] = tr.RowsDeleted
	}
	require.EqualValues(t, 3, got["products"])
	require.EqualValues(t, 5, got["orders"])
	require.EqualValues(t, 2, got["reviews"])
	require.EqualValues(t, 1, got["stores"])
	// 11 = 3 products + 5 orders + 2 reviews + the tenant's own seeded store
	// (seedPurgeFixture seeds the store under this SAME tenant, matching
	// how Purge is actually called in production — see seedPurgeFixture's
	// doc comment).
	require.EqualValues(t, 11, rep.TotalRows, "TotalRows must be the sum, not a count of tables")

	// NOTE: this file is `package tenantpurge_test` (EXTERNAL), so purgePlan
	// is not reachable here — the plan-vs-preview parity property is
	// asserted by TestCountPlan_MatchesPurgePlanTableForTable in the
	// INTERNAL purge_test.go, where it compiles. Here we assert only that
	// every step reports, including the zero-row ones: an omitted zero and
	// an unenumerated table are indistinguishable to a reader.
	prev, err := tenantpurge.Count(context.Background(), db, tenantID, storeIDs)
	require.NoError(t, err)
	require.Equal(t, len(prev.Tables), len(rep.Tables))
	require.Greater(t, len(rep.Tables), 50, "the plan enumerates ~53 tables explicitly")
}

func TestCount_ReportsTheSameRowsAndDestroysNothing(t *testing.T) {
	db := testdb.NewDB(t)
	tenantID, storeIDs := seedPurgeFixture(t, db, map[string]int{"products": 3, "orders": 5})

	rep, err := tenantpurge.Count(context.Background(), db, tenantID, storeIDs)
	require.NoError(t, err)
	// 9 = 3 products + 5 orders + the tenant's own seeded store.
	require.EqualValues(t, 9, rep.TotalRows)

	var products int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM products WHERE tenant_id = ?`, tenantID).Scan(&products).Error)
	require.EqualValues(t, 3, products, "Count must not delete anything")

	var stores int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM stores WHERE tenant_id = ?`, tenantID).Scan(&stores).Error)
	require.EqualValues(t, 1, stores, "Count must not delete the tenant's store either")
}

// A second purge is a no-op, not a partial re-run (#288 AC4).
func TestPurge_SecondRunReportsZeroAndSucceeds(t *testing.T) {
	db := testdb.NewDB(t)
	tenantID, storeIDs := seedPurgeFixture(t, db, map[string]int{"products": 3})

	_, err := tenantpurge.Purge(context.Background(), db, tenantID, storeIDs)
	require.NoError(t, err)

	rep, err := tenantpurge.Purge(context.Background(), db, tenantID, storeIDs)
	require.NoError(t, err)
	require.EqualValues(t, 0, rep.TotalRows)
}

// storeScoped tables (csv_import_jobs, promo_redemptions,
// campaign_email_budget, store_transactional_counter) have NO tenant_id
// column at all — `WHERE store_id IN (...)` is their ONLY scoping. If
// Purge were ever handed a store id that isn't actually the target
// tenant's own, or if storeScoped's WHERE clause regressed to something
// unconditional, these tables would delete another tenant's rows with no
// tenant_id check anywhere to catch it. One store cannot prove store
// scoping (a bug that matches on any store would still pass), and one
// tenant cannot prove tenant isolation (there'd be no second tenant's row
// to leak into) — so this test seeds two tenants, each with their own
// store, and purges only one.
func TestPurge_StoreScopedTablesAreScopedToTheTenantsOwnStores(t *testing.T) {
	// Cleanup list, not a bare NewDB(t): this test deliberately leaves
	// tenant B's rows behind (that is the assertion), so without it every
	// local run accumulates another store_transactional_counter row and
	// another store. store_transactional_counter has no FK to stores, so
	// the stores TRUNCATE ... CASCADE does not reach it — it has to be
	// named. Child before parent, as testdb.NewDB documents.
	db := testdb.NewDB(t, "store_transactional_counter", "stores")
	ctx := context.Background()

	tenantA := uuid.NewString()
	storeA := seedStore(t, db, tenantA)
	tenantB := uuid.NewString()
	storeB := seedStore(t, db, tenantB)

	// store_transactional_counter: (store_id uuid NOT NULL, month date NOT
	// NULL, sent integer NOT NULL DEFAULT 0) — no FKs at all, so a bare
	// INSERT is enough.
	require.NoError(t, db.Exec(
		`INSERT INTO store_transactional_counter (store_id, month, sent) VALUES (?, '2026-08-01', 7)`,
		storeA).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO store_transactional_counter (store_id, month, sent) VALUES (?, '2026-08-01', 7)`,
		storeB).Error)

	rep, err := tenantpurge.Purge(ctx, db, tenantA, []string{storeA})
	require.NoError(t, err)

	var got int64 = -1
	for _, tr := range rep.Tables {
		if tr.Table == "store_transactional_counter" {
			got = tr.RowsDeleted
		}
	}
	require.EqualValues(t, 1, got, "report must show exactly 1 row deleted from store_transactional_counter, not merely non-zero")

	var countA, countB int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM store_transactional_counter WHERE store_id = ?`, storeA).Scan(&countA).Error)
	require.NoError(t, db.Raw(`SELECT count(*) FROM store_transactional_counter WHERE store_id = ?`, storeB).Scan(&countB).Error)
	require.EqualValues(t, 0, countA, "tenant A's store_transactional_counter row must be gone")
	require.EqualValues(t, 1, countB, "tenant B's store_transactional_counter row must survive — cross-tenant leak")
}

// payment_action_reminders holds store_ids keyed by (store_id, offset_key),
// but must be scoped through the tenant via store_subscriptions: the
// payment_action_reminders.store_id column matches store_subscriptions.store_id,
// not store_subscriptions.id. This test seeds both tenants with
// payment_action_reminders, purges one, and verifies that only the purged
// tenant's rows are deleted and the other tenant's rows survive. Without the
// second assertion, a subquery comparing against the wrong column would still
// pass (a too-broad DELETE that matches BOTH tenants would be hidden by the
// presence of ANY rows).
func TestPurge_PaymentActionReminders_DeletesOnlyPurgedTenantRowsViaStoreId(t *testing.T) {
	db := testdb.NewDB(t, "payment_action_reminders", "store_subscriptions", "stores")
	ctx := context.Background()

	tenantA := uuid.NewString()
	storeA := seedStore(t, db, tenantA)
	tenantB := uuid.NewString()
	storeB := seedStore(t, db, tenantB)

	// Seed store_subscriptions rows for each store to establish a realistic fixture.
	// Deletion of payment_action_reminders is via direct store_id matching (storeScoped),
	// not via subquery through store_subscriptions.
	for storeID, tenantID := range map[string]string{storeA: tenantA, storeB: tenantB} {
		require.NoError(t, db.Exec(`
			INSERT INTO store_subscriptions
			  (id, tenant_id, store_id, stripe_customer_id, plan, status)
			VALUES (?, ?, ?, ?, 'pro', 'active')`,
			uuid.NewString(), tenantID, storeID, "cus_"+storeID[:8]).Error)
	}

	// Seed payment_action_reminders rows for both tenants.
	// Each row has (store_id, offset_key) — store_id is the PK component we're testing.
	require.NoError(t, db.Exec(`
		INSERT INTO payment_action_reminders (store_id, offset_key, sent_at)
		VALUES (?, 't_minus_14', now()), (?, 't_minus_7', now())`,
		storeA, storeA).Error)
	require.NoError(t, db.Exec(`
		INSERT INTO payment_action_reminders (store_id, offset_key, sent_at)
		VALUES (?, 't_minus_14', now()), (?, 't_minus_1', now())`,
		storeB, storeB).Error)

	rep, err := tenantpurge.Purge(ctx, db, tenantA, []string{storeA})
	require.NoError(t, err)

	var got int64 = -1
	for _, tr := range rep.Tables {
		if tr.Table == "payment_action_reminders" {
			got = tr.RowsDeleted
		}
	}
	require.EqualValues(t, 2, got, "report must show exactly 2 rows deleted from payment_action_reminders for tenant A")

	var countA, countB int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM payment_action_reminders WHERE store_id = ?`, storeA).Scan(&countA).Error)
	require.NoError(t, db.Raw(`SELECT count(*) FROM payment_action_reminders WHERE store_id = ?`, storeB).Scan(&countB).Error)
	require.EqualValues(t, 0, countA, "tenant A's payment_action_reminders rows must be deleted")
	require.EqualValues(t, 2, countB, "tenant B's payment_action_reminders rows must survive — cross-tenant isolation")
}

// countSequencesForStore returns how many of the two per-store sequences
// migration 000004's trigger creates still exist for storeID.
func countSequencesForStore(t *testing.T, db *gorm.DB, storeID string) int64 {
	t.Helper()
	underscored := strings.ReplaceAll(storeID, "-", "_")
	var n int64
	require.NoError(t, db.Raw(
		`SELECT count(*) FROM pg_class WHERE relkind = 'S' AND relname IN (?, ?)`,
		"mk_seq_order_"+underscored, "mk_seq_return_"+underscored,
	).Scan(&n).Error)
	return n
}

// A purged tenant must leave no per-store sequences behind. The trigger
// creates two per store on INSERT and has no ON DELETE counterpart, and a
// sequence is a catalog relation that the stores CASCADE does not reach —
// so before #436's fix every purge orphaned two catalog objects per store,
// permanently.
//
// The name is spelled out from the raw uuid here rather than taken from
// storeSequenceNames, so the assertion cannot pass by agreeing with a bug
// in the helper it is checking.
func TestIntegration_Purge_DropsPerStoreSequences(t *testing.T) {
	db := testdb.NewDB(t, domainTablesToCleanup...)
	ctx := context.Background()

	tenantID := uuid.NewString()
	storeID := seedStore(t, db, tenantID)
	t.Cleanup(func() {
		underscored := strings.ReplaceAll(storeID, "-", "_")
		db.Exec("DROP SEQUENCE IF EXISTS mk_seq_order_" + underscored)
		db.Exec("DROP SEQUENCE IF EXISTS mk_seq_return_" + underscored)
	})

	require.EqualValues(t, 2, countSequencesForStore(t, db, storeID),
		"the stores AFTER INSERT trigger must have created both sequences")

	if _, err := tenantpurge.Purge(ctx, db, tenantID, []string{storeID}); err != nil {
		t.Fatalf("Purge: %v", err)
	}

	require.EqualValues(t, 0, countSequencesForStore(t, db, storeID),
		"Purge must drop both per-store sequences; leaving them behind is the #436 leak")

	// Idempotent: the drops are IF EXISTS, so a second purge is still a
	// nil-error no-op.
	if _, err := tenantpurge.Purge(ctx, db, tenantID, []string{storeID}); err != nil {
		t.Fatalf("second Purge (idempotency check): %v", err)
	}
}

// A store id that is not a uuid can never reach an identifier position in
// the DROP: Purge fails, and — because the drops run inside the purge
// transaction — the deletes roll back with them rather than leaving the
// tenant half-purged.
func TestIntegration_Purge_RejectsNonUUIDStoreIDAndRollsBack(t *testing.T) {
	db := testdb.NewDB(t, domainTablesToCleanup...)
	ctx := context.Background()

	tenantID := uuid.NewString()
	storeID := seedStore(t, db, tenantID)
	t.Cleanup(func() {
		underscored := strings.ReplaceAll(storeID, "-", "_")
		db.Exec("DROP SEQUENCE IF EXISTS mk_seq_order_" + underscored)
		db.Exec("DROP SEQUENCE IF EXISTS mk_seq_return_" + underscored)
	})

	_, err := tenantpurge.Purge(ctx, db, tenantID, []string{"not-a-uuid"})
	require.Error(t, err, "a non-uuid store id must abort the purge")

	require.EqualValues(t, 1, countRows(t, db, "stores", "tenant_id", tenantID),
		"the failed purge must roll back, leaving the tenant's store intact")
}

// On AWS the app role does not own the per-store sequences (the migrator
// does, via migration 157's SECURITY DEFINER trigger), and only an owner may
// DROP a sequence. Purge must still drop them when run as a non-owner.
func TestIntegration_Purge_DropsPerStoreSequencesAsNonOwner(t *testing.T) {
	db := testdb.NewDB(t, domainTablesToCleanup...)
	ctx := context.Background()

	tenantID := uuid.NewString()
	storeID := seedStore(t, db, tenantID)
	underscored := strings.ReplaceAll(storeID, "-", "_")
	t.Cleanup(func() {
		db.Exec("DROP SEQUENCE IF EXISTS mk_seq_order_" + underscored)
		db.Exec("DROP SEQUENCE IF EXISTS mk_seq_return_" + underscored)
	})

	role := "purge_nonowner_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	require.NoError(t, db.Exec("CREATE ROLE "+role+" NOLOGIN").Error)
	t.Cleanup(func() {
		db.Exec("REVOKE ALL ON ALL TABLES IN SCHEMA public FROM " + role)
		db.Exec("REVOKE ALL ON SCHEMA public FROM " + role)
		db.Exec("DROP ROLE IF EXISTS " + role)
	})
	require.NoError(t, db.Exec("GRANT USAGE ON SCHEMA public TO "+role).Error)
	require.NoError(t, db.Exec("GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO "+role).Error)

	// The AWS situation: a plain DROP by the non-owner is refused.
	plain := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL ROLE " + role).Error; err != nil {
			return err
		}
		return tx.Exec("DROP SEQUENCE mk_seq_order_" + underscored).Error
	})
	require.Error(t, plain, "a non-owner must not be able to DROP the sequence directly")

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL ROLE " + role).Error; err != nil {
			return err
		}
		_, err := tenantpurge.Purge(ctx, tx, tenantID, []string{storeID})
		return err
	})
	require.NoError(t, err, "Purge as a non-owner role")
	require.EqualValues(t, 0, countSequencesForStore(t, db, storeID))
}
