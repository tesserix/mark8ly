//go:build integration

package admin_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// The reviews table has no deleted_at column; the metrics queries filtered on
// it, failed, and the swallowed error read as "No reviews yet".
func TestReviewsMetrics_CountsApprovedReviews(t *testing.T) {
	env := setupOrdersRouter(t)
	storeID, tenantID := seedStoreRow(t, env.db, "")
	userID := uuid.NewString()
	env.fga.Grant(userID, authz.RoleAdmin, tenantID)

	pid := uuid.NewString()
	if err := env.db.Exec(`INSERT INTO products (id, tenant_id, store_id, title, handle, status, vendor_id)
		VALUES (?, ?, ?, 'Saree', ?, 'draft', ?)`,
		pid, tenantID, storeID, "h-"+pid[:8], testdb.SeedVendor(t, env.db, uuid.MustParse(tenantID))).Error; err != nil {
		t.Fatalf("seed product: %v", err)
	}
	for _, r := range []struct {
		rating int
		status string
	}{{5, "approved"}, {4, "approved"}, {1, "rejected"}} {
		if err := env.db.Exec(`INSERT INTO reviews (tenant_id, store_id, product_id, customer_name, customer_email, rating, content, status)
			VALUES (?, ?, ?, 'Asha', ?, ?, 'Nice', ?)`,
			tenantID, storeID, pid, uuid.NewString()+"@example.com", r.rating, r.status).Error; err != nil {
			t.Fatalf("seed review: %v", err)
		}
	}

	r := gin.New()
	admin.RegisterAdmin(r.Group("/api/v1"), admin.Deps{
		DashboardHandler: admin.NewDashboardHandler(env.db, nil),
		AuthzMiddleware:  authz.NewMiddleware(env.fga, nil),
	})
	w := request(t, r, http.MethodGet, "/api/v1/admin/stores/"+storeID+"/dashboard/metrics/reviews?range=7d", nil, authHeaders(userID, tenantID))
	if w.Code != http.StatusOK {
		t.Fatalf("metrics: %d %s", w.Code, w.Body.String())
	}
	var m struct {
		AvgRating    float64          `json:"avg_rating"`
		TotalReviews int64            `json:"total_reviews"`
		Distribution map[string]int64 `json:"distribution"`
		Series       []struct {
			Value float64 `json:"value"`
		} `json:"series"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	if m.TotalReviews != 2 || m.AvgRating != 4.5 {
		t.Errorf("approved reviews in period: got total %d avg %v, want 2 and 4.5 (%s)", m.TotalReviews, m.AvgRating, w.Body.String())
	}
	var perDay float64
	for _, p := range m.Series {
		perDay += p.Value
	}
	if perDay != 2 {
		t.Errorf("series sums to %v, want 2", perDay)
	}
}
