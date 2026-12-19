package admin

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
)

// reviewRepo serves one request; methods the review paths do not use panic through the nil embed.
type reviewRepo struct {
	assistedonboarding.Repository
	req assistedonboarding.Request
}

func (r *reviewRepo) GetByStore(_ context.Context, storeID string) (*assistedonboarding.Request, error) {
	if storeID != r.req.StoreID {
		return nil, nil
	}
	c := r.req
	return &c, nil
}
func (r *reviewRepo) GetByID(_ context.Context, _ string) (*assistedonboarding.Request, error) {
	c := r.req
	return &c, nil
}
func (r *reviewRepo) ListFiles(context.Context, string) ([]assistedonboarding.File, error) {
	return nil, nil
}
func (r *reviewRepo) Review(_ context.Context, req assistedonboarding.Request, to string, change *assistedonboarding.ChangeRequest, _ string, at time.Time) (bool, error) {
	if req.TenantID != r.req.TenantID || r.req.Status != assistedonboarding.StatusReadyForReview {
		return false, nil
	}
	if change != nil {
		r.req.ChangeRequests = append(r.req.ChangeRequests, *change)
	}
	if to == assistedonboarding.StatusCompleted {
		r.req.CompletedAt = &at
	}
	r.req.Status = to
	return true, nil
}

func reviewRouter(repo *reviewRepo, tenant string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewAssistedOnboardingHandler(assistedonboarding.NewService(repo, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil))), nil)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("tenant_id", tenant); c.Set("user_id", "u1"); c.Next() })
	g := r.Group("/stores/:storeId/assisted-onboarding")
	g.GET("", h.Get)
	g.POST("/approve", h.Approve)
	g.POST("/request-changes", h.RequestChanges)
	return r
}

func call(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func underReview() *reviewRepo {
	sent := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	return &reviewRepo{req: assistedonboarding.Request{ID: "r1", TenantID: "t1", StoreID: "s1",
		Status: assistedonboarding.StatusReadyForReview, ReviewRequestedAt: &sent}}
}

func TestAssistedReviewStateIsExposed(t *testing.T) {
	repo := underReview()
	repo.req.ChangeRequests = []assistedonboarding.ChangeRequest{{Note: "Fix the logo", At: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)}}
	rec := call(reviewRouter(repo, "t1"), http.MethodGet, "/stores/s1/assisted-onboarding", "")
	require.Equal(t, http.StatusOK, rec.Code)
	var out struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	require.Equal(t, "ready_for_review", out.Data["status"])
	require.EqualValues(t, 1, out.Data["change_rounds_used"])
	require.EqualValues(t, 2, out.Data["change_rounds_allowed"])
	require.Equal(t, "2026-12-01T09:00:00Z", out.Data["review_requested_at"])
	require.Equal(t, "2026-12-08T09:00:00Z", out.Data["auto_approve_at"])
	require.Equal(t, []any{map[string]any{"note": "Fix the logo", "at": "2026-11-30T00:00:00Z"}}, out.Data["change_requests"])
}

func TestAssistedApprove(t *testing.T) {
	repo := underReview()
	rec := call(reviewRouter(repo, "t1"), http.MethodPost, "/stores/s1/assisted-onboarding/approve", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"status":"completed"`)
	rec = call(reviewRouter(repo, "t1"), http.MethodPost, "/stores/s1/assisted-onboarding/approve", "")
	require.Equal(t, http.StatusConflict, rec.Code)
}

func TestAssistedReviewUsesTheSessionTenantOnly(t *testing.T) {
	repo := underReview()
	r := reviewRouter(repo, "t2")
	rec := call(r, http.MethodPost, "/stores/s1/assisted-onboarding/approve", `{"tenant_id":"t1"}`)
	require.Equal(t, http.StatusNotFound, rec.Code)
	rec = call(r, http.MethodPost, "/stores/s1/assisted-onboarding/request-changes", `{"note":"x","tenant_id":"t1"}`)
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Equal(t, assistedonboarding.StatusReadyForReview, repo.req.Status)
}

func TestAssistedRequestChangesLimit(t *testing.T) {
	repo := underReview()
	r := reviewRouter(repo, "t1")
	require.Equal(t, http.StatusBadRequest, call(r, http.MethodPost, "/stores/s1/assisted-onboarding/request-changes", `{"note":"  "}`).Code)
	for i := 0; i < assistedonboarding.MaxChangeRounds; i++ {
		rec := call(r, http.MethodPost, "/stores/s1/assisted-onboarding/request-changes", `{"note":"Fix the logo"}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), `"status":"changes_requested"`)
		repo.req.Status = assistedonboarding.StatusReadyForReview // staff send it back
	}
	rec := call(r, http.MethodPost, "/stores/s1/assisted-onboarding/request-changes", `{"note":"again"}`)
	require.Equal(t, http.StatusConflict, rec.Code)
	require.Contains(t, rec.Body.String(), `"error":"change_rounds_exhausted"`)
}
