//go:build integration

package platformadmin

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// TestTenantUsagePinsEveryFigure seeds one busy tenant and one idle tenant and
// asks for March 2026. Every fixture that must NOT count sits just outside a
// rule (wrong month, deleted, failed, not active) so each filter is exercised.
func TestTenantUsagePinsEveryFigure(t *testing.T) {
	db := testdb.NewTx(t)
	ctx := context.Background()
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	inMonth := start.Add(10 * 24 * time.Hour)
	before := start.Add(-time.Hour)
	after := end.Add(time.Hour)

	exec := func(sql string, args ...any) {
		t.Helper()
		require.NoError(t, db.Exec(sql, args...).Error)
	}
	newTenant := func(status string) uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO platform.tenants (id, name, owner_user_id, owner_email, status)
		      VALUES (?, 'usage test', ?, ?, ?)`, id, "u-"+id.String(), id.String()+"@example.com", status)
		return id
	}

	busy, idle := newTenant("active"), newTenant("suspended")
	slug := "usage-" + busy.String()[:8]
	exec(`INSERT INTO platform.stores (tenant_id, slug, name, country_code, currency_code, timezone)
	      VALUES (?, ?, 'Usage', 'US', 'USD', 'America/New_York')`, busy, slug)

	store := uuid.New()
	testdb.SeedStore(t, db, busy, store)

	n := 0
	order := func(total, currency string, created time.Time, deleted *time.Time) {
		n++
		num := uuid.NewString()
		exec(`INSERT INTO orders (tenant_id, store_id, order_number, idempotency_key, customer_email,
		        subtotal, grand_total, currency_code, created_at, deleted_at)
		      VALUES (?, ?, ?, ?, 'x@example.com', ?, ?, ?, ?, ?)`,
			busy, store, num[:20], num, total, total, currency, created, deleted)
	}
	order("10.50", "EUR", inMonth, nil)
	order("4.50", "EUR", inMonth, nil)
	order("7.25", "USD", inMonth, nil)
	order("99.00", "EUR", before, nil)   // previous month
	order("99.00", "EUR", after, nil)    // next month
	order("99.00", "USD", inMonth, &end) // soft-deleted

	email := func(status string, created time.Time, tenant *uuid.UUID) {
		exec(`INSERT INTO email_sends (id, tenant_id, recipient, kind, status, created_at)
		      VALUES (?, ?, 'r@example.com', 'test', ?, ?)`, uuid.New(), tenant, status, created)
	}
	email("sent", inMonth, &busy)
	email("delivered", inMonth, &busy) // sent, then delivered
	email("bounced", inMonth, &busy)   // sent, then bounced
	email("failed", inMonth, &busy)
	email("sending", inMonth, &busy)
	email("sent", after, &busy)
	email("sent", inMonth, nil) // platform mail, no tenant

	product := uuid.New()
	exec(`INSERT INTO products (id, tenant_id, store_id, vendor_id, handle, title, status)
	      VALUES (?, ?, ?, ?, ?, 'P', 'draft')`, product, busy, store, uuid.New(), "usage-"+product.String()[:8])
	media := func(bytes int64, created time.Time) {
		exec(`INSERT INTO product_media (product_id, url, storage_key, gcs_path_original, bytes, created_at)
		      VALUES (?, 'u', 'k', 'k', ?, ?)`, product, bytes, created)
	}
	media(1000, before) // stored before the month still counts at month end
	media(500, inMonth)
	media(9999, after) // uploaded after the month ended

	review := uuid.New()
	exec(`INSERT INTO reviews (id, tenant_id, store_id, product_id, customer_name, customer_email, rating, content)
	      VALUES (?, ?, ?, ?, 'n', 'c@example.com', 5, 'ok')`, review, busy, store, product)
	exec(`INSERT INTO review_media (review_id, url, file_size, created_at) VALUES (?, 'u', 200, ?)`, review, inMonth)

	field := uuid.New()
	exec(`INSERT INTO product_personalisation_fields
	        (id, tenant_id, store_id, product_id, key, label, kind, max_images)
	      VALUES (?, ?, ?, ?, 'photo', 'Photo', 'image', 1)`, field, busy, store, product)
	exec(`INSERT INTO personalisation_uploads
	        (tenant_id, store_id, product_id, field_id, cart_token, storage_key_original,
	         content_hash, content_type, size_bytes, original_filename, expires_at, created_at)
	      VALUES (?, ?, ?, ?, ?, 'k', 'h', 'image/jpeg', 1024, 'a.jpg', ?, ?)`,
		busy, store, product, field, uuid.New(), after, inMonth)

	domain := func(status string) {
		exec(`INSERT INTO custom_domains (tenant_id, store_id, domain, cf_api_token_encrypted, status, created_at)
		      VALUES (?, ?, ?, '', ?, ?)`, busy, store, uuid.NewString()+".example.com", status, inMonth)
	}
	domain("active")
	domain("pending")

	// Finished runs, so the one-open-run-per-store index allows several.
	aiRun := func(usd string, requested time.Time) {
		exec(`INSERT INTO assisted_onboarding_requests (tenant_id, store_id, requested_by, kind, status, requested_at, ai_state)
		      VALUES (?, ?, 'owner', 'ai', 'abandoned', ?, jsonb_build_object('usage', jsonb_build_object('usd', ?::numeric)))`,
			busy, store, requested, usd)
	}
	aiRun("0.25", inMonth)
	aiRun("0.5", inMonth)
	aiRun("9", before)

	rows, err := tenantUsage(ctx, db, start, end)
	require.NoError(t, err)

	got := map[uuid.UUID]usageRow{}
	for _, r := range rows {
		got[uuid.MustParse(r.TenantID)] = r
	}

	require.Equal(t, usageRow{
		TenantID:      busy.String(),
		Slug:          slug,
		Status:        "active",
		Orders:        3,
		GMV:           map[string]string{"EUR": "15.00", "USD": "7.25"},
		EmailsSent:    3,
		MediaBytes:    1000 + 500 + 200 + 1024,
		CustomDomains: 1,
		AIUSD:         0.75,
	}, got[busy])

	require.Equal(t, usageRow{
		TenantID: idle.String(),
		Status:   "suspended",
		GMV:      map[string]string{},
	}, got[idle], "a tenant with no usage is still listed, with zeros")
}
