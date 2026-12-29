package platformadmin_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/internal/handlers/platformadmin"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

const (
	assistTenant = "0b6f0c1e-7c2a-4f55-9d0e-1a2b3c4d5e6f"
	assistStore  = "5d1a2b3c-4d5e-4f60-8a7b-9c0d1e2f3a4b"
)

type stubOnboardingSvc struct{ status, grantedBy string }

func (s *stubOnboardingSvc) List(context.Context, string, int, int) ([]assistedonboarding.Summary, int64, error) {
	now := time.Now()
	return []assistedonboarding.Summary{{
		Request: assistedonboarding.Request{ID: "r1", TenantID: assistTenant, StoreID: assistStore, Status: "ready_to_check", Kind: "ai", RequestedAt: &now,
			AI: assistedonboarding.AIState{Usage: &assistedonboarding.AIUsage{Calls: 4, InputTokens: 9000, OutputTokens: 7000, USD: 0.022}}},
		StoreName: "Acme", StoreSlug: "acme", CountryCode: "AU", UploadedFiles: 3,
	}}, 1, nil
}

func (s *stubOnboardingSvc) Detail(_ context.Context, id string) (*assistedonboarding.View, *assistedonboarding.StoreInfo, error) {
	if id == "missing" {
		return nil, nil, apperrors.NotFound("assisted_onboarding")
	}
	now := time.Now()
	sent := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	return &assistedonboarding.View{
		Request: &assistedonboarding.Request{ID: id, TenantID: assistTenant, StoreID: assistStore, Status: "ready_for_review", MerchantNote: "hi", Kind: "ai",
			AI:                assistedonboarding.AIState{Usage: &assistedonboarding.AIUsage{Calls: 4, USD: 0.022}},
			ReviewRequestedAt: &sent, ChangeRequests: []assistedonboarding.ChangeRequest{{Note: "Fix the logo", At: sent.Add(-time.Hour)}}},
		Files: []assistedonboarding.File{{ID: "f1", RelativePath: "data/products.csv", ContentType: "text/csv", UploadedAt: &now}},
	}, &assistedonboarding.StoreInfo{Name: "Acme", Slug: "acme", CountryCode: "AU"}, nil
}

func (s *stubOnboardingSvc) AIUsageTotals(_ context.Context, since time.Time) (assistedonboarding.AIUsageTotals, error) {
	return assistedonboarding.AIUsageTotals{Since: since, Runs: 12, Stores: 3, AIUsage: assistedonboarding.AIUsage{Calls: 40, InputTokens: 100000, OutputTokens: 80000, USD: 0.253}}, nil
}

func (s *stubOnboardingSvc) DownloadURL(_ context.Context, rid, fid string) (*assistedonboarding.Download, error) {
	return &assistedonboarding.Download{
		Request: assistedonboarding.Request{ID: rid, TenantID: assistTenant, StoreID: assistStore},
		File:    assistedonboarding.File{ID: fid, RelativePath: "data/products.csv"},
		URL:     "https://signed.example/x", ExpiresAt: time.Now().Add(time.Minute),
	}, nil
}

func (s *stubOnboardingSvc) SetStatus(_ context.Context, id, to, _, _ string) (*assistedonboarding.Request, error) {
	if to == "draft" {
		return nil, apperrors.InvalidTransition("assisted_onboarding", "requested", to)
	}
	return &assistedonboarding.Request{ID: id, TenantID: assistTenant, StoreID: assistStore, Status: to}, nil
}

func (s *stubOnboardingSvc) AIRunsLeft(context.Context, string) (int, error) { return 0, nil }

func (s *stubOnboardingSvc) GrantAIRuns(_ context.Context, id string, runs int, by, _ string) (*assistedonboarding.Request, int, error) {
	if runs < 1 || runs > 10 {
		return nil, 0, apperrors.ValidationFailed("runs", "grant 1 to 10 runs")
	}
	s.grantedBy = by
	return &assistedonboarding.Request{ID: id, TenantID: assistTenant, StoreID: assistStore}, runs, nil
}

func onboardingRouter(t *testing.T, repo audit.Repository) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	platformadmin.Register(r.Group("/api/v1/platform"), platformadmin.Deps{
		Repo: &stubRepo{}, IAM: testIAM, Emitter: mustEmitter(t, repo), OnboardingRequests: &stubOnboardingSvc{},
	})
	return r
}

func TestOnboardingRequests_ListAndDetail(t *testing.T) {
	r := onboardingRouter(t, &recordingRepo{})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/onboarding-requests", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"store_name":"Acme"`)
	require.Contains(t, rec.Body.String(), `"slack_notified":false`)
	require.Contains(t, rec.Body.String(), `"kind":"ai"`)
	require.Contains(t, rec.Body.String(), `"ai_usage":{"calls":4,"input_tokens":9000,"output_tokens":7000,"usd":0.022}`)

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/onboarding-requests/r1", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "data/products.csv")
	require.NotContains(t, rec.Body.String(), "storage_key", "bucket keys must never reach the console")
	require.Contains(t, rec.Body.String(), `"change_requests":[{"note":"Fix the logo","at":"2026-12-01T08:00:00Z"}]`)
	require.Contains(t, rec.Body.String(), `"change_rounds_used":1`)
	require.Contains(t, rec.Body.String(), `"ai_usage":{"calls":4,"input_tokens":0,"output_tokens":0,"usd":0.022}`)
	require.Contains(t, rec.Body.String(), `"change_rounds_allowed":2`)
	require.Contains(t, rec.Body.String(), `"review_requested_at":"2026-12-01T09:00:00Z"`)
	require.Contains(t, rec.Body.String(), `"auto_approve_at":"2026-12-08T09:00:00Z"`)

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/onboarding-requests/missing", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestOnboardingRequests_DownloadIsAudited(t *testing.T) {
	repo := &recordingRepo{}
	r := onboardingRouter(t, repo)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/onboarding-requests/r1/files/f1/download", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "https://signed.example/x")

	require.Eventually(t, func() bool {
		repo.mu.Lock()
		defer repo.mu.Unlock()
		for _, e := range repo.created {
			if e.Action == "assisted_onboarding.file_downloaded" {
				return true
			}
		}
		return false
	}, 2*time.Second, 20*time.Millisecond, "every file download must leave an audit row")
}

func TestOnboardingRequests_StatusWrite(t *testing.T) {
	r := onboardingRouter(t, &recordingRepo{})
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := authedRequest(t, http.MethodPost, "/api/v1/platform/admin/onboarding-requests/r1/status", []byte(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		return rec
	}
	require.Equal(t, http.StatusOK, post(`{"status":"in_progress"}`).Code)
	require.Equal(t, http.StatusConflict, post(`{"status":"draft"}`).Code)
	require.Equal(t, http.StatusBadRequest, post(`{}`).Code)
}

func TestOnboardingRequests_DownloadsAndWritesNeedAnEmitter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	platformadmin.Register(r.Group("/api/v1/platform"), platformadmin.Deps{
		Repo: &stubRepo{}, IAM: testIAM, OnboardingRequests: &stubOnboardingSvc{},
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/onboarding-requests/r1/files/f1/download", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
}

type unavailableAssistanceAudit struct{ *recordingRepo }

func (unavailableAssistanceAudit) Create(context.Context, *gorm.DB, *audit.Entry) error {
	return errors.New("audit storage unavailable")
}

func TestOnboardingRequests_WithholdDownloadWhenAuditFails(t *testing.T) {
	r := onboardingRouter(t, unavailableAssistanceAudit{&recordingRepo{}})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/onboarding-requests/r1/files/f1/download", nil))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.NotContains(t, rec.Body.String(), "signed.example")
}

func TestOnboardingRequests_AIUsageTotals(t *testing.T) {
	r := onboardingRouter(t, &recordingRepo{})
	for _, q := range []string{"", "?days=7", "?days=9999"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/onboarding-requests/ai-usage"+q, nil))
		require.Equal(t, http.StatusOK, rec.Code, q)
		require.Contains(t, rec.Body.String(), `"runs":12`)
		require.Contains(t, rec.Body.String(), `"usd":0.253`)
		require.Contains(t, rec.Body.String(), `"days":`+map[string]string{"": "30", "?days=7": "7", "?days=9999": "90"}[q])
	}
}

// Staff give a store more AI runs from the console; every grant is audited with who gave it.
func TestOnboardingRequests_GrantAIRuns(t *testing.T) {
	repo := &recordingRepo{}
	r := onboardingRouter(t, repo)
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := authedRequest(t, http.MethodPost, "/api/v1/platform/admin/onboarding-requests/r1/ai-runs", []byte(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		return rec
	}
	rec := post(`{"runs":3,"note":"new season"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"data":{"id":"r1","ai_runs_left":3}}`, rec.Body.String())
	require.Equal(t, 1, repo.count())
	e := repo.first()
	require.Equal(t, "assisted_onboarding.ai_runs_granted", e.Action)
	require.NotNil(t, e.ActorOperatorID, "the grant names the operator")
	require.Equal(t, http.StatusUnprocessableEntity, post(`{"runs":11}`).Code)
	require.Equal(t, http.StatusBadRequest, post(`{}`).Code)

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/onboarding-requests/r1", nil))
	require.Contains(t, rec.Body.String(), `"ai_runs_left":0`)
}
