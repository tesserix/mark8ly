package platformadmin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// UsageHandler serves GET /admin/usage (#1339): what each tenant used in one
// UTC calendar month, so the console can split mark8ly's shared AWS bill
// across tenants. Aggregates only — counts, sums and bytes — never a row a
// customer could be identified from.
//
// `requests` is deliberately absent, not zero: nothing counts requests per
// tenant yet, and the console reads a missing driver as unknown.
type UsageHandler struct {
	db     *gorm.DB
	logger *slog.Logger
	now    func() time.Time
}

// NewUsageHandler constructs the handler. logger may be nil.
func NewUsageHandler(db *gorm.DB, logger *slog.Logger) *UsageHandler {
	return &UsageHandler{db: db, logger: logger, now: time.Now}
}

// Register mounts the route on the supplied group.
func (h *UsageHandler) Register(g *gin.RouterGroup) {
	g.GET("/admin/usage", h.Get)
}

type usageRow struct {
	TenantID      string            `json:"tenantId"`
	Slug          string            `json:"slug"`
	Status        string            `json:"status"`
	Orders        int64             `json:"orders"`
	GMV           map[string]string `json:"gmv"`
	EmailsSent    int64             `json:"emailsSent"`
	MediaBytes    int64             `json:"mediaBytes"`
	CustomDomains int64             `json:"customDomains"`
	// AIUSD is the estimated AI setup spend (gateway list price) of runs requested in the window.
	AIUSD float64 `json:"aiUsd"`
}

type usageResponse struct {
	GeneratedAt string     `json:"generatedAt"`
	Month       string     `json:"month"`
	Tenants     []usageRow `json:"tenants"`
}

var errInvalidMonth = errors.New("month must be YYYY-MM and not in the future")

// usageWindow returns the [start, end) window for month ("YYYY-MM", UTC).
// Empty means the current month. The current month ends at now
// (month-to-date); a future month is invalid.
func usageWindow(month string, now time.Time) (start, end time.Time, err error) {
	now = now.UTC()
	if month == "" {
		month = now.Format("2006-01")
	}
	start, err = time.Parse("2006-01", month)
	if err != nil || start.After(now) {
		return time.Time{}, time.Time{}, errInvalidMonth
	}
	end = start.AddDate(0, 1, 0)
	if end.After(now) {
		end = now
	}
	return start, end, nil
}

// Get handles GET /admin/usage.
func (h *UsageHandler) Get(c *gin.Context) {
	now := h.now().UTC()
	start, end, err := usageWindow(strings.TrimSpace(c.Query("month")), now)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_month", "message": err.Error()})
		return
	}

	rows, err := tenantUsage(c.Request.Context(), h.db, start, end)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("platform tenant usage", "err", err)
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "could not read tenant usage",
		})
		return
	}

	c.JSON(http.StatusOK, usageResponse{
		GeneratedAt: now.Format(time.RFC3339),
		Month:       start.Format("2006-01"),
		Tenants:     rows,
	})
}

// tenantUsage runs one grouped query per metric and merges them by tenant,
// so the cost is a fixed handful of queries however many tenants exist.
//
// Tenants (and their store slugs) live in the platform schema; everything
// else is in public, which is this connection's default search_path.
func tenantUsage(ctx context.Context, db *gorm.DB, start, end time.Time) ([]usageRow, error) {
	db = db.WithContext(ctx)

	// slug: tenants carry none since platform migration 0008 moved it to
	// stores; a tenant's first store is its public identity.
	var tenants []struct {
		ID, Slug, Status string
	}
	if err := db.Raw(`
		SELECT t.id::text AS id, t.status,
		       COALESCE((SELECT s.slug FROM platform.stores s
		                  WHERE s.tenant_id = t.id
		                  ORDER BY s.created_at, s.id LIMIT 1), '') AS slug
		  FROM platform.tenants t
		 ORDER BY t.created_at, t.id`).Scan(&tenants).Error; err != nil {
		return nil, err
	}

	rows := make([]usageRow, len(tenants))
	byID := make(map[string]*usageRow, len(tenants))
	for i, t := range tenants {
		rows[i] = usageRow{TenantID: t.ID, Slug: t.Slug, Status: t.Status, GMV: map[string]string{}}
		byID[t.ID] = &rows[i]
	}

	var gmv []struct {
		TenantID, Currency, Total string
		Orders                    int64
	}
	if err := db.Raw(`
		SELECT tenant_id::text AS tenant_id, currency_code AS currency,
		       SUM(grand_total)::text AS total, COUNT(*) AS orders
		  FROM orders
		 WHERE created_at >= ? AND created_at < ? AND deleted_at IS NULL
		 GROUP BY tenant_id, currency_code`, start, end).Scan(&gmv).Error; err != nil {
		return nil, err
	}
	for _, g := range gmv {
		if r := byID[g.TenantID]; r != nil {
			r.Orders += g.Orders
			r.GMV[g.Currency] = g.Total
		}
	}

	// Each query returns (tenant_id, n); set applies n to the matching field.
	counts := []struct {
		sql  string
		args []any
		set  func(*usageRow, int64)
	}{
		// A send moves on from 'sent' to its delivery outcome (migration
		// 000109), and every one of those was still handed to the provider.
		{`SELECT tenant_id::text AS tenant_id, COUNT(*) AS n
		    FROM email_sends
		   WHERE status IN ('sent', 'delivered', 'bounced', 'complained') AND tenant_id IS NOT NULL
		     AND created_at >= ? AND created_at < ?
		   GROUP BY tenant_id`, []any{start, end}, func(r *usageRow, n int64) { r.EmailsSent = n }},
		// Stored bytes at the window's end: rows created before it that still
		// exist. product_media.bytes, review_media.file_size and
		// personalisation_uploads.size_bytes are the only byte columns.
		{`SELECT tenant_id::text AS tenant_id, SUM(b)::bigint AS n FROM (
		    SELECT p.tenant_id, COALESCE(m.bytes, 0) AS b
		      FROM product_media m JOIN products p ON p.id = m.product_id
		     WHERE m.created_at < ?
		    UNION ALL
		    SELECT r.tenant_id, COALESCE(m.file_size, 0)
		      FROM review_media m JOIN reviews r ON r.id = m.review_id
		     WHERE m.created_at < ?
		    UNION ALL
		    SELECT tenant_id, size_bytes
		      FROM personalisation_uploads
		     WHERE created_at < ?
		  ) x GROUP BY tenant_id`, []any{end, end, end}, func(r *usageRow, n int64) { r.MediaBytes = n }},
		// Active now and existing at the window's end; no status history exists.
		{`SELECT tenant_id::text AS tenant_id, COUNT(*) AS n
		    FROM custom_domains
		   WHERE status = 'active' AND created_at < ?
		   GROUP BY tenant_id`, []any{end}, func(r *usageRow, n int64) { r.CustomDomains = n }},
	}
	for _, q := range counts {
		var res []struct {
			TenantID string
			N        int64
		}
		if err := db.Raw(q.sql, q.args...).Scan(&res).Error; err != nil {
			return nil, err
		}
		for _, x := range res {
			if r := byID[x.TenantID]; r != nil {
				q.set(r, x.N)
			}
		}
	}
	// AI setup runs bill to the AI gateway, not AWS, so they are reported beside the AWS split, never in it.
	var ai []struct {
		TenantID string
		USD      float64
	}
	if err := db.Raw(`
		SELECT tenant_id::text AS tenant_id,
		       SUM((ai_state->'usage'->>'usd')::numeric)::float8 AS usd
		  FROM assisted_onboarding_requests
		 WHERE kind = 'ai' AND ai_state->'usage' IS NOT NULL
		   AND requested_at >= ? AND requested_at < ?
		 GROUP BY tenant_id`, start, end).Scan(&ai).Error; err != nil {
		return nil, err
	}
	for _, x := range ai {
		if r := byID[x.TenantID]; r != nil {
			r.AIUSD = x.USD
		}
	}
	return rows, nil
}
