package admin

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/aigateway"
	"github.com/mark8ly/marketplace-api/internal/aisetup"
	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/onboard"
)

// aiRepo holds one AI run; unused methods panic through the nil embed.
type aiRepo struct {
	assistedonboarding.Repository
	req   assistedonboarding.Request
	files []assistedonboarding.File
}

func (r *aiRepo) GetByStore(_ context.Context, storeID string) (*assistedonboarding.Request, error) {
	if storeID != r.req.StoreID {
		return nil, nil
	}
	c := r.req
	return &c, nil
}
func (r *aiRepo) GetByID(context.Context, string) (*assistedonboarding.Request, error) {
	c := r.req
	return &c, nil
}
func (r *aiRepo) ListFiles(context.Context, string) ([]assistedonboarding.File, error) {
	return r.files, nil
}
func (r *aiRepo) CountAIRuns(context.Context, string, time.Time) (int64, error) { return 0, nil }
func (r *aiRepo) AIConsentedAt(context.Context, string) (*time.Time, error)     { return nil, nil }
func (r *aiRepo) AIRunsLeft(context.Context, string) (int, error)               { return 3, nil }
func (r *aiRepo) GrantAIRuns(context.Context, string, string, int, string, string) error {
	return nil
}
func (r *aiRepo) CountTenantAIRuns(context.Context, string, time.Time) (int64, error) {
	return 0, nil
}
func (r *aiRepo) StartAI(_ context.Context, _ assistedonboarding.Request, by string, _ time.Time, st assistedonboarding.AIState) (bool, error) {
	if r.req.Status != assistedonboarding.StatusDraft && r.req.Status != assistedonboarding.StatusFailed {
		return false, nil
	}
	r.req.Status, r.req.Kind, r.req.ConsentBy, r.req.AI = assistedonboarding.StatusReading, assistedonboarding.KindAI, by, st
	return true, nil
}
func (r *aiRepo) UpdateAI(_ context.Context, _ string, from []string, to string, st assistedonboarding.AIState) (bool, error) {
	if !slices.Contains(from, r.req.Status) {
		return false, nil
	}
	r.req.Status, r.req.AI = to, st
	return true, nil
}
func (r *aiRepo) ToStaff(_ context.Context, _ string, from []string, note, _ string, _ time.Time) (bool, error) {
	if !slices.Contains(from, r.req.Status) {
		return false, nil
	}
	r.req.Status, r.req.Kind, r.req.MerchantNote = assistedonboarding.StatusRequested, assistedonboarding.KindStaff, note
	return true, nil
}

type noJobs struct{ staged []string }

func (j *noJobs) Enqueue(_ context.Context, stage, _ string) error {
	j.staged = append(j.staged, stage)
	return nil
}

type stubAI struct{}

func (stubAI) JSON(context.Context, string, string, string, map[string]any, any) (aigateway.Usage, error) {
	return aigateway.Usage{}, nil
}

func aiRouter(repo *aiRepo, jobs *noJobs, enabled bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewAssistedOnboardingHandler(assistedonboarding.NewService(repo, nil, nil, log), log)
	if enabled {
		h.WithAI(aisetup.NewRunner(repo, nil, stubAI{}, nil, log).WithJobs(jobs))
	}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("tenant_id", "t1"); c.Set("user_id", "u1"); c.Next() })
	g := r.Group("/stores/:storeId/assisted-onboarding")
	g.GET("", h.Get)
	g.POST("/ai/start", h.StartAI)
	g.PUT("/ai/plan", h.SavePlan)
	g.PUT("/ai/pages", h.SavePages)
	g.POST("/ai/create", h.CreateAI)
	g.POST("/ai/ask-person", h.AskPerson)
	g.POST("/ai/start-over", h.StartOver)
	return r
}

func aiBody(t *testing.T, raw []byte) assistedRequestResponse {
	var out struct{ Data assistedRequestResponse }
	require.NoError(t, json.Unmarshal(raw, &out))
	return out.Data
}

func uploaded(path string) assistedonboarding.File {
	at := time.Now()
	return assistedonboarding.File{ID: path, RelativePath: path, StorageKey: "k/" + path, SizeBytes: 100, UploadedAt: &at}
}

func TestAIStartRoute(t *testing.T) {
	repo := &aiRepo{req: assistedonboarding.Request{ID: "r1", TenantID: "t1", StoreID: "s1", Kind: assistedonboarding.KindAI, Status: assistedonboarding.StatusDraft}}
	jobs := &noJobs{}
	r := aiRouter(repo, jobs, true)

	require.Equal(t, http.StatusBadRequest, call(r, "POST", "/stores/s1/assisted-onboarding/ai/start", `{"consent":true}`).Code, "no product file yet")
	repo.files = []assistedonboarding.File{uploaded("data/products.csv")}
	require.Equal(t, http.StatusBadRequest, call(r, "POST", "/stores/s1/assisted-onboarding/ai/start", `{"consent":false}`).Code, "consent is required")
	require.Equal(t, http.StatusBadRequest, call(r, "POST", "/stores/s1/assisted-onboarding/ai/start", `{"consent":true,"about":{"site_url":"http://old.example"}}`).Code, "https only")

	rec := call(r, "POST", "/stores/s1/assisted-onboarding/ai/start", `{"consent":true,"about":{"site_url":"old.example"}}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := aiBody(t, rec.Body.Bytes())
	require.Equal(t, assistedonboarding.StatusReading, got.Status)
	require.True(t, got.AIEnabled)
	require.Equal(t, "https://old.example", got.AI.About.SiteURL)
	require.Equal(t, []string{aisetup.StageRead}, jobs.staged)
	require.Equal(t, http.StatusConflict, call(r, "POST", "/stores/s1/assisted-onboarding/ai/start", `{"consent":true}`).Code, "already reading")
	require.Equal(t, http.StatusNotFound, call(r, "POST", "/stores/other/assisted-onboarding/ai/start", `{"consent":true}`).Code)
}

func TestAIRoutesOffWithoutGateway(t *testing.T) {
	repo := &aiRepo{req: assistedonboarding.Request{ID: "r1", TenantID: "t1", StoreID: "s1", Status: assistedonboarding.StatusDraft}}
	r := aiRouter(repo, &noJobs{}, false)
	require.False(t, aiBody(t, call(r, "GET", "/stores/s1/assisted-onboarding", "").Body.Bytes()).AIEnabled)
	require.Equal(t, http.StatusNotFound, call(r, "POST", "/stores/s1/assisted-onboarding/ai/start", `{"consent":true}`).Code)
	require.Equal(t, http.StatusNotFound, call(r, "POST", "/stores/s1/assisted-onboarding/ai/create", ``).Code)
}

func checkedPlan() *onboard.Plan {
	p := onboard.Validate(onboard.Plan{
		Categories: []onboard.Category{{Code: "shirts", Name: "Shirts"}},
		Products:   []onboard.Product{{Code: "blue", Title: "Blue", Category: "shirts", Status: "active", Variants: []onboard.Variant{{SKU: "B-1", Price: "10"}}}},
	})
	return &p
}

func TestAIPlanAndCreateRoutes(t *testing.T) {
	repo := &aiRepo{req: assistedonboarding.Request{ID: "r1", TenantID: "t1", StoreID: "s1", Kind: assistedonboarding.KindAI,
		Status: assistedonboarding.StatusReadyToCheck, AI: assistedonboarding.AIState{Plan: checkedPlan(), Photos: map[string][]string{"blue": {"images/blue.jpg"}}}}}
	jobs := &noJobs{}
	r := aiRouter(repo, jobs, true)

	// The seller's edit breaks a price: saved, flagged, and Create refuses.
	bad := *checkedPlan()
	bad.Products[0].Variants[0].Price = "ten"
	raw, _ := json.Marshal(bad)
	rec := call(r, "PUT", "/stores/s1/assisted-onboarding/ai/plan", string(raw))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotEmpty(t, aiBody(t, rec.Body.Bytes()).AI.Plan.Issues)
	require.Equal(t, http.StatusBadRequest, call(r, "POST", "/stores/s1/assisted-onboarding/ai/create", ``).Code)

	// Skipping the product drops its photos too.
	skipped := *checkedPlan()
	skipped.Products = nil
	raw, _ = json.Marshal(skipped)
	got := aiBody(t, call(r, "PUT", "/stores/s1/assisted-onboarding/ai/plan", string(raw)).Body.Bytes())
	require.Empty(t, got.AI.Plan.Issues)
	require.Empty(t, got.AI.Photos)

	rec = call(r, "POST", "/stores/s1/assisted-onboarding/ai/create", ``)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, assistedonboarding.StatusCreating, aiBody(t, rec.Body.Bytes()).Status)
	require.Equal(t, []string{aisetup.StageCreate}, jobs.staged)
	require.Equal(t, http.StatusConflict, call(r, "POST", "/stores/s1/assisted-onboarding/ai/create", ``).Code, "already creating")
	require.Equal(t, http.StatusConflict, call(r, "PUT", "/stores/s1/assisted-onboarding/ai/plan", string(raw)).Code, "no edits while creating")
}

func TestAIAskPersonAndStartOverRoutes(t *testing.T) {
	repo := &aiRepo{req: assistedonboarding.Request{ID: "r1", TenantID: "t1", StoreID: "s1", Kind: assistedonboarding.KindAI, Status: assistedonboarding.StatusFailed}}
	r := aiRouter(repo, &noJobs{}, true)

	rec := call(r, "POST", "/stores/s1/assisted-onboarding/ai/start-over", ``)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.Equal(t, assistedonboarding.StatusAbandoned, repo.req.Status)

	repo.req.Status = assistedonboarding.StatusReadyToCheck
	require.Equal(t, http.StatusBadRequest, call(r, "POST", "/stores/s1/assisted-onboarding/ai/ask-person", `{"note":"help"}`).Code, "consent is required")
	rec = call(r, "POST", "/stores/s1/assisted-onboarding/ai/ask-person", `{"note":"help","consent":true}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := aiBody(t, rec.Body.Bytes())
	require.Equal(t, assistedonboarding.StatusRequested, got.Status)
	require.Equal(t, assistedonboarding.KindStaff, got.Kind)
	require.Nil(t, got.AI, "a staff request carries no AI state")
}

func TestAIPagesRoute(t *testing.T) {
	repo := &aiRepo{req: assistedonboarding.Request{ID: "r1", TenantID: "t1", StoreID: "s1", Kind: assistedonboarding.KindAI,
		Status: assistedonboarding.StatusReadyToCheck, AI: assistedonboarding.AIState{Plan: checkedPlan(), Pages: &assistedonboarding.PagesState{
			Pages: []assistedonboarding.PageDraftItem{{Slug: "faq", Title: "FAQ", Body: "AI faq", Status: "draft", Source: "ai"}}}}}}
	r := aiRouter(repo, &noJobs{}, true)

	require.Equal(t, http.StatusBadRequest, call(r, "POST", "/stores/s1/assisted-onboarding/ai/create", ``).Code, "a page is still a draft")
	require.Equal(t, http.StatusBadRequest, call(r, "PUT", "/stores/s1/assisted-onboarding/ai/pages", `{"pages":[{"slug":"careers","status":"approved"}]}`).Code)

	rec := call(r, "PUT", "/stores/s1/assisted-onboarding/ai/pages", `{"pages":[{"slug":"faq","status":"approved","title":"Questions","body":"Edited"}]}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := aiBody(t, rec.Body.Bytes()).AI.Pages.Pages[0]
	require.Equal(t, "Edited", got.Body)
	require.Equal(t, http.StatusOK, call(r, "POST", "/stores/s1/assisted-onboarding/ai/create", ``).Code)
}

type recMail struct{ kinds []string }

func (m *recMail) MailOwner(_ context.Context, kind string, r assistedonboarding.Request) {
	m.kinds = append(m.kinds, kind+":"+r.StoreID)
}

func TestMobileAssistedStatusAndEmailLink(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &aiRepo{req: assistedonboarding.Request{ID: "r1", TenantID: "t1", StoreID: "s1", Kind: assistedonboarding.KindAI,
		Status: assistedonboarding.StatusReadyToCheck, AI: assistedonboarding.AIState{Plan: checkedPlan()}}}
	mail := &recMail{}
	h := NewAssistedOnboardingHandler(assistedonboarding.NewService(repo, nil, nil, log).WithOwnerMail(mail), log).
		WithAI(aisetup.NewRunner(repo, nil, stubAI{}, nil, log))
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("tenant_id", "t1"); c.Set("user_id", "u1"); c.Next() })
	g := r.Group("/stores/:storeId/assisted-onboarding")
	g.GET("/status", h.MobileStatus)
	g.POST("/email-link", h.EmailLink)

	rec := call(r, "GET", "/stores/s1/assisted-onboarding/status", ``)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"data":{"status":"ready_to_check","kind":"ai","ai_enabled":true,"open":true}}`, rec.Body.String(), "no plan, files or prices for the app")

	rec = call(r, "POST", "/stores/s1/assisted-onboarding/email-link", ``)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.Equal(t, []string{aisetup.MailSetupLink + ":s1"}, mail.kinds)
}
