// Package tenantpurge deletes every row belonging to a single tenant across
// every marketplace-api domain table, in FK-safe order, inside one
// transaction. It is the destructive half of the tenant hard-delete flow —
// internal/billingarchive.Builder runs BEFORE this and persists the 7-year
// retention record that purge must never touch.
//
// # Design: plan is pure, execution is a thin wrapper
//
// purgePlan is a pure function — (tenantID, storeIDs) -> ordered
// []deleteStep — with no DB dependency, so the ORDER and SCOPE of every
// delete is unit-testable without a live Postgres connection (see
// purge_test.go). Purge itself just runs the plan inside db.Transaction.
//
// # Table list derivation
//
// The ordered table list in purgePlan was derived by reading every
// migration in services/marketplace-api/migrations/*.sql (000001 through
// 000096) — not by trusting a hand-copied list. That reading surfaced
// several corrections to a naively-copied table list:
//
//   - "webhook_events" (migration 000008) has NO tenant_id, store_id, or
//     order_id column at all — it cannot be scoped to a tenant. The
//     correctly-scoped Stripe webhook idempotency table is
//     "stripe_webhook_events" (migration 000043/000041 comment), which DOES
//     carry tenant_id/store_id and is what this package purges instead.
//   - "shipment_cancel_actions" and "refund_transactions_saga" are not
//     tables — they are columns ALTERed onto the existing "shipments" and
//     "refund_transactions" tables (migrations 000096, 000092-000094).
//   - Several tables have NO FK to stores(id) at all and so are NOT swept
//     by the final stores CASCADE: notifications, pages, customer_loyalties,
//     referrals, support_tickets, promo_redemptions, campaign_email_budget,
//     store_transactional_counter, warehouses, and more. These all need
//     explicit steps below; see the per-group comments.
//
// # Tables deliberately EXCLUDED from the plan
//
// Global reference data (never tenant-scoped, must never be touched):
//   - supported_countries, fx_rates, shipping_zones
//   - email_templates (shared transactional template catalog, no tenant_id)
//   - user_profiles (one row per GIP user, not owned by a single tenant)
//   - promo_codes (admin-created Stripe coupon catalog, no tenant_id)
//   - signup_anomaly_log (global daily cron marker, no tenant_id)
//
// Legally-protected / append-only tables — excluded because deleting them
// would destroy records that must outlive the tenant for compliance.
//
// NOTE, corrected 2026-08-25 against production: an earlier version of
// this comment said these tables were ALSO protected by the database,
// because "the DB role has DELETE revoked". That is FALSE for all four.
// The service connects as `marketplace_api`, which OWNS every one of them
// with full arwdDxt — migration 000045/000075/000050's `REVOKE ... FROM
// PUBLIC` never applied to the owner. Nothing in the database stops a
// future step from deleting them. This Go list and purge_test.go's
// protectedTables are the ONLY things that do.
//
//   - business_entity_attestations — KYB attestation log.
//   - app_contract_attestations — Apple 4.2.6 attestation log.
//   - subscription_plan_change_audit — append-only billing-change trail.
//   - billing_archive — populated by internal/billingarchive.Builder AFTER
//     a store hard-delete specifically so it SURVIVES the tenant's own
//     deletion (7-year GDPR/tax retention, §23.2). It is keyed by
//     original_tenant_id/original_store_id, not tenant_id/store_id — that
//     rename is itself a signal it has a different lifecycle. Purging it
//     here would delete the compliance record the purge is meant to leave
//     behind.
//
// Partially excluded:
//   - audit_logs rows with actor_type = 'operator'. These are PLATFORM
//     GOVERNANCE records — what an operator did TO a tenant — not tenant
//     data, and they must outlive the tenant for the same reason
//     billing_archive does. Load-bearing, not tidiness: the purge writes
//     its own tenant.purged row AFTER the purge transaction commits, and
//     platform-api's outbox drainer re-runs this same plan ~1s later as
//     the durability backstop. Without the predicate the backstop deletes
//     the record of the destruction it is backing up. See the inline
//     comment on the audit_logs step in group 5.
//
// break_glass_lockouts was the one table where the privilege claim was
// true — owned by `postgres` in production, so marketplace_api had no
// DELETE and including it would abort the whole single-tx purge
// (SQLSTATE 42501). #457 transferred ownership; #469 then added it to the
// plan. Its tenant_id is NULLABLE, and rows with no tenant are
// platform-wide lockouts that a tenant-scoped DELETE must never match.
//
// See task-1-report.md for the full per-table FK/scoping audit.
package tenantpurge

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/blobreap"

	"github.com/mark8ly/marketplace-api/internal/order"
)

// deleteStep is one DELETE statement in the purge plan.
type deleteStep struct {
	// table is the table this step deletes from — used for error context
	// and asserted on directly by the unit tests (order + scope).
	table string
	// sql is a raw parameterized DELETE statement using `?` placeholders.
	sql string
	// args are the positional args for sql's `?` placeholders, in order.
	args []any
}

// TableResult is one table's contribution to a purge or a preview.
type TableResult struct {
	Table       string `json:"table"`
	RowsDeleted int64  `json:"rows"`
}

// Report is what a purge destroyed, or what a preview would destroy.
//
// It lists EVERY step in the plan, including the zero-row ones: to a
// reader, an omitted zero and a table the plan never reaches are
// indistinguishable, and showing what the plan reaches is the whole point
// of the preview.
type Report struct {
	Tables    []TableResult `json:"tables"`
	TotalRows int64         `json:"total_rows"`
	// Blobs is what happened to the GCS objects those rows pointed at
	// (#961). Zero on a purge run without a reaper wired, which is the
	// pre-#961 behaviour and is reported rather than implied.
	Blobs blobreap.Outcome `json:"blobs"`
}

// Purge deletes every row belonging to tenantID across every
// marketplace-api domain table, inside a single transaction, in FK-safe
// order. It never touches global reference tables or the legally-protected
// retention/append-only tables — see the package doc comment for the full
// list and rationale.
//
// After the last delete, and inside the same transaction, Purge drops the
// per-store Postgres sequences migration 000004's AFTER INSERT trigger
// created for each of storeIDs — see dropStoreSequences. That step is not a
// deleteStep and does not appear in the returned Report; both facts are
// explained there.
//
// Purge is idempotent: every delete is a `WHERE` clause that matches zero
// rows on a second run and the sequence drops use IF EXISTS, so calling
// Purge twice for the same tenant is safe and returns nil both times.
func Purge(ctx context.Context, db *gorm.DB, tenantID string, storeIDs []string) (Report, error) {
	return PurgeWithReaper(ctx, db, tenantID, storeIDs, nil)
}

// PurgeWithReaper is Purge, plus destruction of the GCS objects the
// deleted rows referenced (#961).
//
// A nil reaper keeps the SQL-only behaviour and reports every reference
// as skipped, so a deployment with no bucket says so in its report
// instead of showing a clean zero.
//
// The objects are destroyed AFTER the transaction commits, and a failure
// there does not fail the purge: the rows are already gone, which is the
// part the deletion request was about, and re-running would re-report
// zero rows. The outcome lands on the Report instead, where an operator
// can see exactly how many objects outlived their rows.
func PurgeWithReaper(
	ctx context.Context,
	db *gorm.DB,
	tenantID string,
	storeIDs []string,
	reaper *blobreap.Reaper,
) (Report, error) {
	if db == nil {
		return Report{}, fmt.Errorf("tenantpurge: db must not be nil")
	}
	if tenantID == "" {
		return Report{}, fmt.Errorf("tenantpurge: tenantID must not be empty")
	}

	steps := purgePlan(tenantID, storeIDs)
	rep := Report{Tables: make([]TableResult, 0, len(steps))}

	// Collected inside the transaction and consumed after it commits: the
	// rows naming these objects are about to be deleted.
	var blobRefs []string

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rep.Tables = rep.Tables[:0]
		rep.TotalRows = 0
		blobRefs = nil

		refs, cErr := collectBlobRefs(ctx, tx, tenantID)
		if cErr != nil {
			return cErr
		}
		blobRefs = refs

		for _, step := range steps {
			res := tx.Exec(step.sql, step.args...)
			if res.Error != nil {
				return fmt.Errorf("tenantpurge: delete from %s: %w", step.table, res.Error)
			}
			rep.Tables = append(rep.Tables, TableResult{Table: step.table, RowsDeleted: res.RowsAffected})
			rep.TotalRows += res.RowsAffected
		}
		// AFTER the final `stores` delete, and inside the same transaction:
		// DDL is transactional in Postgres, so the drops commit or roll back
		// atomically with the deletes above. Doing it before the delete would
		// leave a live store whose sequences NextDocumentNumber needs, for as
		// long as the transaction ran.
		return dropStoreSequences(tx, storeIDs)
	})
	if err != nil {
		return Report{}, err
	}

	// Objects last, and only after the commit — blobreap asks the
	// database what SURVIVES, and inside the transaction the answer would
	// still contain the rows just deleted, so nothing would ever be
	// reaped.
	rep.Blobs = reaper.Reap(ctx, blobRefs)

	return rep, nil
}

// Count runs the purge plan's enumeration with SELECT count(*) in place of
// DELETE. It destroys nothing and is what backs the operator preview
// (#288). It derives from countPlan, which derives from the same table
// list as purgePlan, so a preview can never enumerate a different set of
// tables from the purge it previews.
func Count(ctx context.Context, db *gorm.DB, tenantID string, storeIDs []string) (Report, error) {
	if db == nil {
		return Report{}, fmt.Errorf("tenantpurge: db must not be nil")
	}
	if tenantID == "" {
		return Report{}, fmt.Errorf("tenantpurge: tenantID must not be empty")
	}

	steps := countPlan(tenantID, storeIDs)
	rep := Report{Tables: make([]TableResult, 0, len(steps))}
	for _, step := range steps {
		var n int64
		if err := db.WithContext(ctx).Raw(step.sql, step.args...).Scan(&n).Error; err != nil {
			return Report{}, fmt.Errorf("tenantpurge: count %s: %w", step.table, err)
		}
		rep.Tables = append(rep.Tables, TableResult{Table: step.table, RowsDeleted: n})
		rep.TotalRows += n
	}
	return rep, nil
}

// GormPurger binds a *gorm.DB into Purge and Count so consumers can depend
// on a two-method interface of their own rather than on package-level
// functions. NewGormPurger returns the CONCRETE *GormPurger, never an
// interface: this package must never import a consumer package (e.g.
// internal/handlers/platformadmin) to return one of its interface types —
// the dependency runs the other way. *GormPurger satisfies any consumer's
// locally-declared Purge/Count interface structurally.
type GormPurger struct {
	db     *gorm.DB
	reaper *blobreap.Reaper
}

// NewGormPurger constructs a GormPurger bound to db.
func NewGormPurger(db *gorm.DB) *GormPurger { return &GormPurger{db: db} }

// WithReaper wires object destruction (#961). Without it a purge deletes
// rows only — the pre-#961 behaviour — and every referenced object is
// reported as skipped rather than quietly left behind.
func (g *GormPurger) WithReaper(r *blobreap.Reaper) *GormPurger {
	g.reaper = r
	return g
}

// Purge delegates to the package-level Purge with the bound db.
func (g *GormPurger) Purge(ctx context.Context, tenantID string, storeIDs []string) (Report, error) {
	return PurgeWithReaper(ctx, g.db, tenantID, storeIDs, g.reaper)
}

// Count delegates to the package-level Count with the bound db.
func (g *GormPurger) Count(ctx context.Context, tenantID string, storeIDs []string) (Report, error) {
	return Count(ctx, g.db, tenantID, storeIDs)
}

// countPlan mirrors purgePlan step for step, rewriting each DELETE as the
// equivalent SELECT count(*). It is derived from purgePlan rather than
// written out a second time — a hand-maintained twin of a hand-maintained
// list is how the two enumerations in this service came to disagree.
func countPlan(tenantID string, storeIDs []string) []deleteStep {
	steps := purgePlan(tenantID, storeIDs)
	out := make([]deleteStep, 0, len(steps))
	for _, s := range steps {
		out = append(out, deleteStep{
			table: s.table,
			sql:   "SELECT count(*) FROM" + strings.TrimPrefix(s.sql, "DELETE FROM"),
			args:  s.args,
		})
	}
	return out
}

// purgePlan builds the ordered list of deletes for tenantID/storeIDs. It has
// no DB dependency — every table name, FK edge, and scoping decision below
// is backed by a specific migration file, cited inline.
//
// globalDenyTables (never touched) and the append-only/legal-retention
// exclusions are documented in the package doc comment above and are
// enforced simply by never appearing in this function.
func purgePlan(tenantID string, storeIDs []string) []deleteStep {
	var steps []deleteStep

	// ------------------------------------------------------------------
	// Group 1 — Financial/audit leaves, FIRST. Order is load-bearing:
	// real-money tables reference each other with RESTRICT (the default
	// when a migration omits ON DELETE), so the referencing row must be
	// gone before the referenced row can be deleted.
	//
	//   refund_transactions.payment_transaction_id -> payment_transactions   RESTRICT (000008)
	//   platform_fee_ledger.order_id               -> orders                RESTRICT (000008, no ON DELETE)
	//   coupon_usage.order_id                      -> orders                RESTRICT (000009, no ON DELETE)
	//   payment_transactions.order_id              -> orders                RESTRICT (000008)
	//   shipments.order_id                         -> orders                RESTRICT (000008)
	//
	// order_tax_lines actually CASCADEs from orders (000008), but is listed
	// explicitly here for auditability — a redundant scoped delete is
	// harmless. webhook_events (000008) has no tenant/store/order column at
	// all and is intentionally excluded (see package doc); the correctly
	// scoped table is stripe_webhook_events (000043).
	// ------------------------------------------------------------------
	steps = append(steps,
		tenantScoped("refund_audit", tenantID),        // 000062: tenant_id, store_id
		tenantScoped("refund_transactions", tenantID), // 000008+000092-094: tenant_id
		tenantScoped("platform_fee_ledger", tenantID), // 000008: tenant_id, store_id
		subquery("order_tax_lines", "order_id", "orders", tenantID),
		tenantScoped("coupon_usage", tenantID),          // 000009: tenant_id
		tenantScoped("stripe_webhook_events", tenantID), // 000043: tenant_id (nullable)
		tenantScoped("payment_transactions", tenantID),  // 000008: tenant_id, store_id
		tenantScoped("shippit_commands", tenantID),      // 000200: metadata-only remote operation state
		tenantScoped("shipments", tenantID),             // 000008: tenant_id, store_id
	)

	// ------------------------------------------------------------------
	// Group 2 — Order children, then orders itself.
	//
	//   return_items.order_item_id -> order_items  RESTRICT (000002)
	//   returns.order_id           -> orders        RESTRICT (000002)
	//   csv_import_jobs.store_id   -> stores         RESTRICT (000007, no ON DELETE)
	//
	// order_events/order_addresses/order_items all CASCADE from orders
	// (000002) and would be swept by the "orders" delete below; listed
	// explicitly anyway for auditability, same rationale as order_tax_lines.
	// abandoned_carts and csv_import_jobs have no FK to orders and are not
	// swept by anything else, so they need their own steps regardless.
	// ------------------------------------------------------------------
	steps = append(steps,
		subquery("return_items", "return_id", "returns", tenantID),
		tenantScoped("returns", tenantID), // 000002: tenant_id, store_id
		subquery("order_events", "order_id", "orders", tenantID),
		subquery("order_addresses", "order_id", "orders", tenantID),
		subquery("order_items", "order_id", "orders", tenantID),
		tenantScoped("orders", tenantID),                       // 000002: tenant_id, store_id
		tenantScoped("abandoned_carts", tenantID),              // 000002: tenant_id, store_id
		storeScoped("csv_import_jobs", storeIDs),               // 000007: store_id only, no tenant_id
		tenantScoped("assisted_onboarding_requests", tenantID), // 000208: files cascade
	)

	// ------------------------------------------------------------------
	// Group 3 — Product/review subtree, then products, then categories.
	//
	//   product_categories.category_id -> categories  RESTRICT (000001)
	//   categories.store_id            -> stores        RESTRICT (000001)
	//   products.store_id              -> stores          RESTRICT (000001)
	//
	// product_options/product_option_values/product_variants/
	// variant_option_values/variant_stock/product_media all CASCADE from
	// products (directly or via a 2-level chain) and are swept by the
	// "products" delete below — no explicit steps needed for those.
	// product_categories, review_reactions/replies/media, reviews, and
	// wishlists are listed explicitly (children before their parent, per
	// design) even though most of these edges are also CASCADE, so a
	// second run / partial-failure retry stays correct either way.
	// ------------------------------------------------------------------
	steps = append(steps,
		subquery("product_categories", "product_id", "products", tenantID),
		subquery("review_reactions", "review_id", "reviews", tenantID),
		subquery("review_replies", "review_id", "reviews", tenantID),
		subquery("review_media", "review_id", "reviews", tenantID),
		tenantScoped("reviews", tenantID),                      // 000017: tenant_id, store_id
		tenantScoped("wishlists", tenantID),                    // 000018: tenant_id, store_id
		tenantScoped("product_notify_subscriptions", tenantID), // 000023: tenant_id
		tenantScoped("products", tenantID),                     // 000001: tenant_id, store_id
		tenantScoped("categories", tenantID),                   // 000001: tenant_id, store_id
	)

	// ------------------------------------------------------------------
	// Group 4 — vendors, AFTER products (products.vendor_id is NOT NULL
	// since 000028). No enforced DB FK exists from products.vendor_id to
	// vendors(id) — verified: no "REFERENCES vendors" anywhere in the
	// migrations — but the ordering is kept per the intended design.
	// vendors has tenant_id only (no store_id, no FK to stores at all;
	// 000027), so it is never swept by anything else.
	// ------------------------------------------------------------------
	steps = append(steps, tenantScoped("vendors", tenantID))

	// ------------------------------------------------------------------
	// Group 5 — Tenant-only tables with no FK to stores(id), so the final
	// stores CASCADE (group 6) does NOT reach them. Order among these is
	// mostly free except one real edge:
	//
	//   referrals.referrer_id/referee_id -> customer_loyalties  RESTRICT (000011, no ON DELETE)
	//
	// so referrals must precede customer_loyalties. loyalty_transactions
	// CASCADEs from customer_loyalties (000011) and needs no explicit step.
	// ------------------------------------------------------------------
	steps = append(steps,
		tenantScoped("tenant_sso_user_mappings", tenantID), // 000071: tenant_id (PK part)
		tenantScoped("tenant_sso_configs", tenantID),       // 000070: tenant_id (PK)
		tenantScoped("storefront_push_tokens", tenantID),   // 000022: tenant_id
		tenantScoped("admin_push_tokens", tenantID),        // 000021: tenant_id, store_id
		// break_glass_lockouts links a tenant to an HMAC'd client IP, which
		// is pseudonymous personal data, so it goes with the tenant (#469).
		//
		// It was excluded until 2026-08-30 because it COULD NOT be deleted:
		// the table was owned by `postgres` in production, marketplace_api had
		// no DELETE, and including it aborted the whole single-tx purge
		// (SQLSTATE 42501). #457 transferred ownership and removed that
		// constraint.
		//
		// tenant_id is NULLABLE and that matters here: a row with no tenant is
		// an IP-level lockout belonging to nobody, earned against the platform
		// rather than one merchant. `WHERE tenant_id = ?` never matches NULL,
		// so those survive — which is the point, not an accident. Widening this
		// predicate would let any purge clear a live platform-wide lockout. See
		// TestPurgePlan_BreakGlassLockoutsNeverTouchesNullTenantRows.
		tenantScoped("break_glass_lockouts", tenantID),  // 000073: tenant_id (nullable)
		tenantScoped("break_glass_accounts", tenantID),  // 000072: tenant_id (PK)
		tenantScoped("enterprise_api_keys", tenantID),   // 000068: tenant_id, store_id
		tenantScoped("webhook_subscriptions", tenantID), // 000126: tenant_id, store_id
		// PURGED, not excluded. The row is operational state — the coupon this
		// service applies to subscriptions the tenant creates later — so once
		// the tenant is gone there is nothing left for it to act on, and a
		// surviving row would be a live instruction aimed at a tenant that no
		// longer exists.
		//
		// It is NOT the record of the grant, which is what makes purging it
		// safe: who granted the discount and why lives in the console's
		// `tenant_pricing_override_coupons` (tesserix-home 0047), and the
		// operator's act of applying it is an `actor_type = 'operator'` row in
		// audit_logs, which the predicate above deliberately spares. Both
		// survive this purge, so nothing accountable is destroyed by it.
		tenantScoped("tenant_applied_discounts", tenantID), // 000132: tenant_id
		// audit_logs is tenant-scoped EXCEPT for operator rows. A platform
		// operator's action against a tenant (suspend, trial extend, purge)
		// is a governance record about the OPERATOR, not tenant data, and it
		// must outlive the tenant for the same reason billing_archive does.
		//
		// This is load-bearing, not tidiness: the purge's OWN audit row is
		// written AFTER the purge commits, and platform-api's outbox drainer
		// then runs this same plan a second time ~1s later via
		// POST /internal/tenants/:id/purge. Without this predicate the
		// backstop deletes the record of the destruction it is backing up —
		// an irreversible action, reported as audited, recorded nowhere.
		//
		// No `actor_type IS NULL` branch: actor_type is NOT NULL DEFAULT
		// 'user' (migration 000035_audit_logs.up.sql, widened to admit
		// 'operator' by 000101), verified against production 2026-08-25 —
		// information_schema reports is_nullable = NO. A condition that can
		// never fire would only imply the column is nullable.
		deleteStep{
			table: "audit_logs", // 000035: tenant_id, store_id, actor_type
			sql:   "DELETE FROM audit_logs WHERE tenant_id = ? AND actor_type <> 'operator'",
			args:  []any{tenantID},
		},
		storeScoped("payment_action_reminders", storeIDs),     // 000057+000106: store_id only, no tenant_id
		tenantScoped("trial_reminders", tenantID),             // 000088: tenant_id, store_id
		tenantScoped("shipping_connection_grants", tenantID),  // 000200: before warehouses; no plaintext credentials
		tenantScoped("warehouses", tenantID),                  // 000095: tenant_id, store_id
		tenantScoped("white_label_app_lifecycle", tenantID),   // 000048ish: tenant_id, store_id
		tenantScoped("white_label_app_state", tenantID),       // 000076: tenant_id, store_id
		tenantScoped("referrals", tenantID),                   // 000011: tenant_id, store_id — before customer_loyalties
		tenantScoped("customer_loyalties", tenantID),          // 000011: tenant_id, store_id
		tenantScoped("sea_manual_review_queue", tenantID),     // 000065: tenant_id, store_id
		tenantScoped("tax_validation_outage_log", tenantID),   // 000066: tenant_id (nullable)
		tenantScoped("migration_fast_path_reviews", tenantID), // 000051: tenant_id, store_id
		tenantScoped("customer_erasure_requests", tenantID),   // 000059: tenant_id, store_id
		tenantScoped("email_sends", tenantID),                 // 000108: tenant_id (nullable), store_id — holds the customer's address in `recipient`
		storeScoped("promo_redemptions", storeIDs),            // 000061: store_id only, no tenant_id
		storeScoped("campaign_email_budget", storeIDs),        // 000047ish: store_id only, no tenant_id
		storeScoped("store_delivery_options", storeIDs),       // 000150: tenant_id + store_id
		storeScoped("store_couriers", storeIDs),               // 000150: tenant_id + store_id
		storeScoped("store_transactional_counter", storeIDs),  // 000064: store_id only, no tenant_id
		tenantScoped("notifications", tenantID),               // 000016: tenant_id, store_id — NOT cascade-linked to stores
		tenantScoped("pages", tenantID),                       // 000028ish: tenant_id, store_id — NOT cascade-linked to stores
		tenantScoped("support_tickets", tenantID),             // 000089: tenant_id, store_id (support_ticket_replies CASCADEs from it)
		tenantScoped("outbox_events", tenantID),               // 000001: tenant_id
		tenantScoped("idempotency_keys", tenantID),            // 000001: tenant_id
		tenantScoped("tenant_members", tenantID),              // 000154: tenant_id, no FK (tenants are in platform)
		storeScoped("store_members", storeIDs),                // 000154: store_id only, no FK to stores
		storeScoped("merchant_push_outbox", storeIDs),         // 000162: store_id only, no FK to stores
		tenantScoped("user_sessions", tenantID),               // 000156: tenant_id TEXT, session registry rows
	)

	// ------------------------------------------------------------------
	// Group 6 — stores LAST. Its ON DELETE CASCADE sweeps every remaining
	// store-scoped config/child table in one statement: store_watermarks,
	// payment_gateway_configs, shipping_carrier_configs,
	// platform_fee_configs, tax_provider_configs, coupons,
	// customer_segments, campaigns (-> campaign_recipients),
	// gift_cards (-> gift_card_transactions), loyalty_programs,
	// customer_profiles (-> customer_addresses), custom_domains,
	// store_subscriptions,
	// notification_preferences, tickets (-> ticket_replies), store_branding.
	// All of these CASCADE directly or transitively from stores(id) — see
	// task-1-report.md for the per-table citation — so no explicit steps
	// are listed for them; a redundant explicit delete would be harmless
	// but adds no safety since the FK graph already guarantees it.
	// ------------------------------------------------------------------
	steps = append(steps, tenantScoped("stores", tenantID)) // 000001: tenant_id (PK id)

	return steps
}

// tenantScoped builds a `DELETE FROM <table> WHERE tenant_id = ?` step.
func tenantScoped(table, tenantID string) deleteStep {
	return deleteStep{
		table: table,
		sql:   fmt.Sprintf("DELETE FROM %s WHERE tenant_id = ?", table),
		args:  []any{tenantID},
	}
}

// storeScoped builds a `DELETE FROM <table> WHERE store_id IN (...)` step
// for tables that carry store_id but no tenant_id column. When storeIDs is
// empty the clause becomes `IN (NULL)`, which matches zero rows — a safe,
// syntactically-valid no-op rather than an `IN ()` syntax error.
func storeScoped(table string, storeIDs []string) deleteStep {
	return deleteStep{
		table: table,
		sql:   fmt.Sprintf("DELETE FROM %s WHERE store_id IN (%s)", table, placeholders(len(storeIDs))),
		args:  toAnySlice(storeIDs),
	}
}

// subquery builds a `DELETE FROM <table> WHERE <fkCol> IN (SELECT id FROM
// <parentTable> WHERE tenant_id = ?)` step, for child tables that carry
// neither tenant_id nor store_id themselves (e.g. order_items only has
// order_id) and so must be scoped through their tenant-scoped parent.
func subquery(table, fkCol, parentTable, tenantID string) deleteStep {
	return deleteStep{
		table: table,
		sql: fmt.Sprintf(
			"DELETE FROM %s WHERE %s IN (SELECT id FROM %s WHERE tenant_id = ?)",
			table, fkCol, parentTable,
		),
		args: []any{tenantID},
	}
}

// placeholders returns n comma-joined `?` placeholders, or the literal
// "NULL" when n is zero (see storeScoped).
func placeholders(n int) string {
	if n == 0 {
		return "NULL"
	}
	parts := make([]string, n)
	for i := range parts {
		parts[i] = "?"
	}
	return strings.Join(parts, ", ")
}

// toAnySlice adapts a []string to []any for tx.Exec's variadic args.
func toAnySlice(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// sequenceKinds are the two document kinds migration 000004's
// stores_after_insert_create_sequences trigger creates a sequence for on
// every stores INSERT. Kept as data so storeSequenceNames and any future
// caller cannot disagree about how many there are.
var sequenceKinds = []string{"order", "return"}

// storeSequenceNames maps store ids to the Postgres sequence names that
// migration 000004's AFTER INSERT trigger created for them — two per store,
// mk_seq_order_<id> and mk_seq_return_<id>.
//
// Pure and unit-testable, deliberately: the names go into an identifier
// position in DDL (see dropStoreSequences), which is the one place a bind
// value cannot go, so the safety of the whole step rests on this function
// and nothing else. Every id is parsed as a uuid before it is used, so the
// only characters that can reach the SQL are the [a-z0-9_] that
// order.SequenceName produces from a canonical uuid. An unparseable id is
// an error, not a skip: it means the caller handed Purge something that was
// never a store id, and quietly dropping nothing would leave the sequences
// orphaned exactly as before.
//
// The name format is order.SequenceName's, not a second copy of it — the
// trigger, the nextval caller and the drop must all agree, and a
// hand-written duplicate is how they would stop agreeing.
func storeSequenceNames(storeIDs []string) ([]string, error) {
	names := make([]string, 0, len(storeIDs)*len(sequenceKinds))
	for _, id := range storeIDs {
		parsed, err := uuid.Parse(id)
		if err != nil {
			return nil, fmt.Errorf("tenantpurge: store id %q is not a uuid: %w", id, err)
		}
		for _, kind := range sequenceKinds {
			names = append(names, order.SequenceName(parsed, kind))
		}
	}
	return names, nil
}

// dropStoreSequences drops the per-store sequences for storeIDs. It runs as
// a step of the purge transaction rather than as a deleteStep in purgePlan,
// for a structural reason: every deleteStep is a parameterized statement,
// and `DROP SEQUENCE ?` is not valid SQL — a sequence name is an
// identifier, never a bind value. purgePlan stays pure and fully
// parameterized; this is the one thing that cannot be expressed there.
//
// Nothing in the database does this for us. The trigger creates the
// sequences on INSERT and has no ON DELETE counterpart, and a sequence is a
// catalog relation, so the `stores` delete's CASCADE does not reach it.
// Before this step a purged tenant orphaned two catalog objects per store,
// permanently and monotonically (#436).
//
// IF EXISTS keeps the step idempotent, matching Purge's contract: a second
// purge of the same tenant drops nothing and returns nil.
//
// The result is deliberately NOT reported. Report lists TableResults —
// (table, rows) pairs — and a DROP has neither: there is no table, and
// RowsAffected is meaningless for DDL. Report is documented as listing
// every step of the PLAN including the zero-row ones, and this is not a
// plan step; countPlan derives from purgePlan, so Count could not preview a
// DROP either. A synthetic zero-row entry would read to an operator as "a
// table that held nothing", which is a different and false claim.
func dropStoreSequences(tx *gorm.DB, storeIDs []string) error {
	// Validates every id is a uuid before anything is dropped.
	if _, err := storeSequenceNames(storeIDs); err != nil {
		return err
	}
	// mk_drop_store_sequences (migration 158) runs as the sequences' owner;
	// the app role may not DROP them itself.
	for _, id := range storeIDs {
		if err := tx.Exec("SELECT mk_drop_store_sequences(?::uuid)", id).Error; err != nil {
			return fmt.Errorf("tenantpurge: drop sequences for store %s: %w", id, err)
		}
	}
	return nil
}
