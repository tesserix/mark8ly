package aisetup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mark8ly/marketplace-api/internal/aigateway"
	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
	"github.com/mark8ly/onboard"
)

// Stages a job runs; each message carries only the request ID.
const (
	StageRead   = "read"
	StageCreate = "create"
)

// Mail kinds for the seller.
const (
	MailReadyToCheck = "ready_to_check"
	MailSetupDone    = "setup_done"
)

// Jobs runs a stage of a run in the background (in process locally, SQS + Lambda when deployed).
type Jobs interface {
	Enqueue(ctx context.Context, stage, requestID string) error
}

// Blobs signs reads of the private bucket, where the seller's files are.
type Blobs interface {
	SignedReadURL(ctx context.Context, key string, expires time.Duration) (string, time.Time, error)
}

// Alerts tells the team about runs that need a person (stuck or Create failed).
type Alerts interface {
	Alert(ctx context.Context, r assistedonboarding.Request, problem string)
}

// Runner drives AI runs: start, read and map, seller edits, create.
type Runner struct {
	repo    assistedonboarding.Repository
	blobs   Blobs
	ai      JSONer
	jobs    Jobs
	callers func(r assistedonboarding.Request) onboard.Caller
	mail    assistedonboarding.OwnerMailer
	alerts  Alerts
	log     *slog.Logger
	http    *http.Client
	now     func() time.Time
	pages   PageApplier
}

// PageApplier writes approved pages, footer links and SEO after the catalogue (phase 3); nil skips it.
type PageApplier interface {
	ApplyPages(ctx context.Context, c onboard.Caller, r assistedonboarding.Request) (*onboard.StepResult, *assistedonboarding.PagesState)
}

func NewRunner(repo assistedonboarding.Repository, blobs Blobs, ai JSONer, callers func(assistedonboarding.Request) onboard.Caller, log *slog.Logger) *Runner {
	return &Runner{repo: repo, blobs: blobs, ai: ai, callers: callers, log: log, now: time.Now,
		http: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (r *Runner) WithJobs(j Jobs) *Runner                           { r.jobs = j; return r }
func (r *Runner) WithMail(m assistedonboarding.OwnerMailer) *Runner { r.mail = m; return r }
func (r *Runner) WithAlerts(a Alerts) *Runner                       { r.alerts = a; return r }
func (r *Runner) WithPages(p PageApplier) *Runner                   { r.pages = p; return r }

// Enabled reports whether AI runs can start (a gateway is configured).
func (r *Runner) Enabled() bool { return r != nil && r.ai != nil }

func (r *Runner) open(ctx context.Context, tenantID, storeID string, states ...string) (*assistedonboarding.Request, error) {
	req, err := r.repo.GetByStore(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if req == nil || req.TenantID != tenantID || req.StoreID != storeID {
		return nil, apperrors.NotFound("assisted_onboarding")
	}
	for _, s := range states {
		if req.Status == s && (req.Kind == assistedonboarding.KindAI || req.Status == assistedonboarding.StatusDraft) {
			return req, nil
		}
	}
	return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, "")
}

func checkAbout(a assistedonboarding.About) (assistedonboarding.About, error) {
	a.SiteURL, a.ReturnsRule, a.Description, a.Note = strings.TrimSpace(a.SiteURL), strings.TrimSpace(a.ReturnsRule), strings.TrimSpace(a.Description), strings.TrimSpace(a.Note)
	if a.SiteURL != "" {
		if !strings.Contains(a.SiteURL, "://") {
			a.SiteURL = "https://" + a.SiteURL
		}
		u, err := url.Parse(a.SiteURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(a.SiteURL) > 300 {
			return a, apperrors.ValidationFailed("site_url", "use your shop's https:// address")
		}
	}
	for field, v := range map[string]string{"returns_rule": a.ReturnsRule, "description": a.Description, "note": a.Note} {
		if utf8.RuneCountInString(v) > 2000 {
			return a, apperrors.ValidationFailed(field, "up to 2,000 characters")
		}
	}
	return a, nil
}

func isData(rel string) bool {
	ext := strings.ToLower(path.Ext(rel))
	return strings.HasPrefix(rel, "data/") && (ext == ".csv" || ext == ".xlsx")
}

// Start begins an AI run on the store's draft (or retries a failed one).
func (r *Runner) Start(ctx context.Context, tenantID, storeID, userID string, consent bool, about assistedonboarding.About) (*assistedonboarding.Request, error) {
	if !r.Enabled() {
		return nil, apperrors.New(apperrors.CodeForbidden, "AI setup is not available yet")
	}
	if !consent {
		return nil, apperrors.ValidationFailed("consent", "confirm that your files may be read with AI")
	}
	about, err := checkAbout(about)
	if err != nil {
		return nil, err
	}
	req, err := r.open(ctx, tenantID, storeID, assistedonboarding.StatusDraft, assistedonboarding.StatusFailed)
	if err != nil {
		return nil, err
	}
	files, err := r.repo.ListFiles(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	var dataBytes int64
	hasData := false
	for _, f := range files {
		if f.UploadedAt != nil && isData(f.RelativePath) {
			hasData, dataBytes = true, dataBytes+f.SizeBytes
		}
	}
	if !hasData {
		return nil, apperrors.ValidationFailed("files", "add at least one product file (.csv or .xlsx)")
	}
	if dataBytes > assistedonboarding.MaxDataBytes {
		return nil, apperrors.ValidationFailed("files", "product files can be up to 20 MB in total")
	}
	n, err := r.repo.CountAIRuns(ctx, storeID, r.now().Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	if n >= assistedonboarding.MaxAIRunsPerDay {
		return nil, apperrors.New(apperrors.CodeRateLimited, "you can start 3 AI setups a day; try again tomorrow or ask a person")
	}
	st := assistedonboarding.AIState{About: about, Progress: "Reading your files"}
	if req.Status == assistedonboarding.StatusFailed {
		st.Retries = req.AI.Retries + 1
	}
	ok, err := r.repo.StartAI(ctx, *req, userID, r.now().UTC(), st)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, assistedonboarding.StatusReading)
	}
	if err := r.jobs.Enqueue(ctx, StageRead, req.ID); err != nil {
		r.fail(ctx, req.ID, assistedonboarding.StatusReading, "We could not start reading your files. Try again.")
		return nil, err
	}
	return r.repo.GetByID(ctx, req.ID)
}

// Run executes one stage for a request; it is what the job consumer calls.
func (r *Runner) Run(ctx context.Context, stage, requestID string) error {
	switch stage {
	case StageRead:
		return r.read(ctx, requestID)
	case StageCreate:
		return r.create(ctx, requestID)
	}
	return fmt.Errorf("aisetup: unknown stage %q", stage)
}

func (r *Runner) fail(ctx context.Context, id, from, msg string) {
	req, err := r.repo.GetByID(ctx, id)
	if err != nil {
		return
	}
	st := req.AI
	st.Error, st.Progress = msg, ""
	if ok, _ := r.repo.UpdateAI(ctx, id, []string{from}, assistedonboarding.StatusFailed, st); ok && r.alerts != nil {
		req.AI = st
		r.alerts.Alert(ctx, *req, "AI setup is stuck: "+msg)
	}
}

func (r *Runner) fetch(ctx context.Context, key string, max int64) ([]byte, error) {
	u, _, err := r.blobs.SignedReadURL(ctx, key, 10*time.Minute)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	res, err := r.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aisetup: reading file: status %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || int64(len(data)) > max {
		return nil, fmt.Errorf("aisetup: file too large or unreadable")
	}
	return data, nil
}

func friendly(err error) string {
	switch {
	case errors.Is(err, ErrTooBig):
		return "Your files are larger than one run can read. Split them into smaller files, or ask a person."
	case errors.Is(err, aigateway.ErrDenied), errors.Is(err, aigateway.ErrUnavailable):
		return "Our AI service is busy. Try again in a few minutes, or ask a person."
	case errors.Is(err, aigateway.ErrBadOutput):
		return "We could not make sense of these files. Try again, or ask a person."
	}
	return "Something went wrong while reading your files. Try again, or ask a person."
}

func (r *Runner) read(ctx context.Context, id string) error {
	req, err := r.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if req.Status != assistedonboarding.StatusReading {
		return nil // already handled (a retried message)
	}
	files, err := r.repo.ListFiles(ctx, id)
	if err != nil {
		return err
	}
	var sheets []SheetFile
	var images []string
	st := req.AI
	st.NotImported, st.Notes, st.Error = nil, nil, ""
	for _, f := range files {
		if f.UploadedAt == nil {
			continue
		}
		if strings.HasPrefix(f.RelativePath, "images/") {
			images = append(images, f.RelativePath)
			continue
		}
		if !isData(f.RelativePath) {
			continue
		}
		data, err := r.fetch(ctx, f.StorageKey, assistedonboarding.MaxDataFileBytes)
		if err != nil {
			st.NotImported = append(st.NotImported, Skipped{What: f.RelativePath, Reason: "we could not read this file", File: f.RelativePath})
			continue
		}
		got, err := onboard.ReadSheets(f.RelativePath, data)
		if err != nil {
			st.NotImported = append(st.NotImported, Skipped{What: f.RelativePath, Reason: err.Error(), File: f.RelativePath})
			continue
		}
		names := make([]string, 0, len(got))
		for n := range got {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if rows := trimRows(got[n]); len(rows) >= 2 && !strings.EqualFold(n, "Guide") {
				sheets = append(sheets, SheetFile{File: path.Base(f.RelativePath), Sheet: n, Rows: rows})
			}
		}
	}
	if len(sheets) == 0 {
		r.fail(ctx, id, assistedonboarding.StatusReading, "We could not find product rows in your files. Upload a .csv or .xlsx export with a header row.")
		return nil
	}
	info, err := r.repo.StoreInfo(ctx, req.StoreID)
	if err != nil {
		return err
	}
	res, err := Map(ctx, r.ai, sheets, Store{Name: info.Name, Country: info.CountryCode, Currency: info.Currency})
	r.log.Info("aisetup: mapped", "request_id", id, "sheets", len(sheets), "input_tokens", res.Usage.InputTokens, "output_tokens", res.Usage.OutputTokens, "err", err)
	if err != nil {
		r.fail(ctx, id, assistedonboarding.StatusReading, friendly(err))
		return nil
	}
	plan := res.Plan
	if len(plan.Products) > assistedonboarding.MaxProducts {
		for _, p := range plan.Products[assistedonboarding.MaxProducts:] {
			st.NotImported = append(st.NotImported, Skipped{What: p.Title, Reason: "one setup imports up to 500 products"})
		}
		plan.Products = plan.Products[:assistedonboarding.MaxProducts]
	}
	plan = check(plan)
	photos, unmatched := MatchPhotos(images, plan)
	for _, p := range unmatched {
		st.NotImported = append(st.NotImported, Skipped{What: path.Base(p), Reason: "no product with this file or folder name", File: p})
	}
	st.Plan, st.Sources, st.Photos, st.Progress = &plan, res.Sources, photos, ""
	st.Notes = res.Notes
	st.NotImported = append(st.NotImported, res.NotImported...)
	if ok, err := r.repo.UpdateAI(ctx, id, []string{assistedonboarding.StatusReading}, assistedonboarding.StatusReadyToCheck, st); err != nil || !ok {
		return err
	}
	req.AI, req.Status = st, assistedonboarding.StatusReadyToCheck
	r.mailOwner(ctx, MailReadyToCheck, req)
	return nil
}

func trimRows(rows [][]string) [][]string {
	var out [][]string
	for _, row := range rows {
		for _, c := range row {
			if strings.TrimSpace(c) != "" {
				out = append(out, row)
				break
			}
		}
	}
	return out
}

func (r *Runner) mailOwner(ctx context.Context, kind string, req *assistedonboarding.Request) {
	if r.mail != nil {
		r.mail.MailOwner(ctx, kind, *req)
	}
}

// SavePlan stores the seller's edits (fixes and skips) after checking them with the workbook rules.
func (r *Runner) SavePlan(ctx context.Context, tenantID, storeID string, p onboard.Plan) (*assistedonboarding.Request, error) {
	req, err := r.open(ctx, tenantID, storeID, assistedonboarding.StatusReadyToCheck)
	if err != nil {
		return nil, err
	}
	p.Issues, p.Warnings = nil, nil
	if len(p.Products) > assistedonboarding.MaxProducts {
		return nil, apperrors.ValidationFailed("products", "one setup imports up to 500 products")
	}
	checked := check(p)
	st := req.AI
	st.Plan = &checked
	keep := map[string]bool{}
	for _, pr := range checked.Products {
		keep[pr.Code] = true
	}
	for code := range st.Photos {
		if !keep[code] {
			delete(st.Photos, code)
		}
	}
	ok, err := r.repo.UpdateAI(ctx, req.ID, []string{assistedonboarding.StatusReadyToCheck}, assistedonboarding.StatusReadyToCheck, st)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, assistedonboarding.StatusReadyToCheck)
	}
	return r.repo.GetByID(ctx, req.ID)
}

// Create starts building the checked plan in the store.
func (r *Runner) Create(ctx context.Context, tenantID, storeID string) (*assistedonboarding.Request, error) {
	req, err := r.open(ctx, tenantID, storeID, assistedonboarding.StatusReadyToCheck)
	if err != nil {
		return nil, err
	}
	if req.AI.Plan == nil || len(req.AI.Plan.Issues) > 0 {
		return nil, apperrors.ValidationFailed("plan", "fix or skip every row that needs attention first")
	}
	st := req.AI
	st.Progress, st.Error = "Creating your store", ""
	ok, err := r.repo.UpdateAI(ctx, req.ID, []string{assistedonboarding.StatusReadyToCheck}, assistedonboarding.StatusCreating, st)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, assistedonboarding.StatusCreating)
	}
	if err := r.jobs.Enqueue(ctx, StageCreate, req.ID); err != nil {
		_, _ = r.repo.UpdateAI(ctx, req.ID, []string{assistedonboarding.StatusCreating}, assistedonboarding.StatusReadyToCheck, req.AI)
		return nil, err
	}
	return r.repo.GetByID(ctx, req.ID)
}

func (r *Runner) create(ctx context.Context, id string) error {
	req, err := r.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if req.Status != assistedonboarding.StatusCreating || req.AI.Plan == nil {
		return nil
	}
	files, err := r.repo.ListFiles(ctx, id)
	if err != nil {
		return err
	}
	keys := map[string]string{}
	for _, f := range files {
		if f.UploadedAt != nil {
			keys[f.RelativePath] = f.StorageKey
		}
	}
	st := req.AI
	final := onboard.Validate(*req.AI.Plan)
	if len(final.Issues) > 0 {
		st.Progress, st.Error = "", "Some rows still need your attention. Fix or skip them, then create again."
		_, err := r.repo.UpdateAI(ctx, id, []string{assistedonboarding.StatusCreating}, assistedonboarding.StatusReadyToCheck, st)
		return err
	}
	c := r.callers(*req)
	report := onboard.Apply(ctx, c, &final, onboard.Options{Images: newPhotoFS(ctx, r, req.AI.Photos, keys)})
	if r.pages != nil {
		if step, pages := r.pages.ApplyPages(ctx, c, *req); step != nil {
			report.Steps = append(report.Steps, step)
			report.Failed += len(step.Failed)
			st.Pages = pages
		}
	}
	st.Report, st.Progress = &report, ""
	to := assistedonboarding.StatusCompleted
	if report.Failed > 0 {
		// Back to the check step: Create again retries only what is missing.
		to, st.Error = assistedonboarding.StatusReadyToCheck, fmt.Sprintf("%d items could not be created. Create again to retry them.", report.Failed)
	}
	if ok, err := r.repo.UpdateAI(ctx, id, []string{assistedonboarding.StatusCreating}, to, st); err != nil || !ok {
		return err
	}
	req.AI, req.Status = st, to
	if to == assistedonboarding.StatusCompleted {
		r.mailOwner(ctx, MailSetupDone, req)
	} else if r.alerts != nil {
		r.alerts.Alert(ctx, *req, st.Error)
	}
	return nil
}

// check attaches the workbook rules' issues to the plan without dropping any row, so the
// seller can fix each one in place, and drops categories no product uses (keeping parents).
// Create runs onboard.Validate again and applies its result.
func check(p onboard.Plan) onboard.Plan {
	v := onboard.Validate(p)
	p.Issues, p.Warnings = v.Issues, v.Warnings
	used := map[string]bool{}
	parent := map[string]string{}
	for _, c := range p.Categories {
		parent[c.Code] = c.Parent
	}
	for _, pr := range p.Products {
		for c := pr.Category; c != "" && !used[c]; c = parent[c] {
			used[c] = true
		}
	}
	kept := p.Categories[:0:0]
	for _, c := range p.Categories {
		if used[c.Code] {
			kept = append(kept, c)
		}
	}
	p.Categories = kept
	return p
}
