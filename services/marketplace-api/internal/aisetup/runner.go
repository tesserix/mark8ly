package aisetup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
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
	MailSetupLink    = assistedonboarding.MailSetupLink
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
	site    SiteReader
}

// SiteReader reads a few pages of the seller's current website (Fetcher in production).
type SiteReader interface {
	FetchSite(ctx context.Context, url string) ([]Page, error)
}

func NewRunner(repo assistedonboarding.Repository, blobs Blobs, ai JSONer, callers func(assistedonboarding.Request) onboard.Caller, log *slog.Logger) *Runner {
	return &Runner{repo: repo, blobs: blobs, ai: ai, callers: callers, log: log, now: time.Now, site: NewFetcher(),
		http: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (r *Runner) WithJobs(j Jobs) *Runner                           { r.jobs = j; return r }
func (r *Runner) WithMail(m assistedonboarding.OwnerMailer) *Runner { r.mail = m; return r }
func (r *Runner) WithAlerts(a Alerts) *Runner                       { r.alerts = a; return r }
func (r *Runner) WithSite(s SiteReader) *Runner                     { r.site = s; return r }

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
		// A later run reuses consent given on a finished run; the screen shows when it was given.
		at, err := r.repo.AIConsentedAt(ctx, storeID)
		if err != nil {
			return nil, err
		}
		if at == nil {
			return nil, apperrors.ValidationFailed("consent", "confirm that your files may be read with AI")
		}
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
	if n >= assistedonboarding.MaxAIAttemptsPerDay {
		return nil, apperrors.New(apperrors.CodeRateLimited, "you have tried AI setup 5 times today; try again tomorrow or ask our team")
	}
	left, err := r.repo.AIRunsLeft(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if left <= 0 {
		return nil, apperrors.New(apperrors.CodeRateLimited, "this store has used its 3 AI setups; ask our team instead, or contact support for more")
	}
	if n, err = r.repo.CountTenantAIRuns(ctx, tenantID, r.now().Add(-24*time.Hour)); err != nil {
		return nil, err
	}
	if n >= assistedonboarding.MaxTenantAIRunsPerDay {
		return nil, apperrors.New(apperrors.CodeRateLimited, "your account has used today's AI setups; try again tomorrow or ask a person")
	}
	st := assistedonboarding.AIState{About: about, Progress: ProgressReading}
	if req.Status == assistedonboarding.StatusFailed {
		st.Retries, st.Usage = req.AI.Retries+1, req.AI.Usage // a retry is billed too; keep the spend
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

// Progress lines the seller sees while a run reads; the admin page shows them as steps, matched by prefix.
const (
	ProgressReading  = "Reading your files"
	ProgressMatching = "Matching your products"
	ProgressPages    = "Writing your pages and search descriptions"
)

// progress saves the step a reading run is on. Best effort: a failed write only leaves the page one step behind.
func (r *Runner) progress(ctx context.Context, id string, st *assistedonboarding.AIState, msg string, ai *meter) {
	st.Progress = msg
	u := ai.Usage()
	st.Usage = &u // saved as it goes, so a run that fails or is cut off still shows what it spent
	if _, err := r.repo.UpdateAI(ctx, id, []string{assistedonboarding.StatusReading}, assistedonboarding.StatusReading, *st); err != nil {
		r.log.Warn("aisetup: save progress", "request_id", id, "err", err)
	}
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
	var images, docs []string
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
		if strings.HasPrefix(f.RelativePath, "docs/") {
			data, err := r.fetch(ctx, f.StorageKey, assistedonboarding.MaxDataFileBytes)
			if err == nil {
				var text string
				if text, err = ExtractText(f.RelativePath, data); err == nil {
					docs = append(docs, path.Base(f.RelativePath)+":\n"+text)
					continue
				}
			}
			st.NotImported = append(st.NotImported, Skipped{What: path.Base(f.RelativePath), Reason: "we could not read the text of this document", File: f.RelativePath})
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
			rows := trimRows(got[n])
			if len(rows) < 2 || strings.EqualFold(n, "Guide") {
				continue
			}
			if personalSheet(rows[0]) {
				st.NotImported = append(st.NotImported, Skipped{What: path.Base(f.RelativePath) + " › " + n, Reason: "looks like customer or order details, so we did not send it to AI", File: f.RelativePath})
				continue
			}
			sheets = append(sheets, SheetFile{File: path.Base(f.RelativePath), Sheet: n, Rows: rows})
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
	ai := &meter{ai: r.ai}
	if st.Usage != nil {
		ai.u = *st.Usage // a retried run keeps counting from its earlier attempts
		ai.u.USD = 0
	}
	res, err := Map(ctx, ai, sheets, Store{Name: info.Name, Country: info.CountryCode, Currency: info.Currency, Warehouses: info.Warehouses}, func(part, parts int) {
		msg := ProgressMatching
		if parts > 1 {
			msg += fmt.Sprintf(" (part %d of %d)", part, parts)
		}
		r.progress(ctx, id, &st, msg, ai)
	})
	r.log.Info("aisetup: mapped", "request_id", id, "sheets", len(sheets), "usage_in", res.Usage.InputTokens, "usage_out", res.Usage.OutputTokens, "err", err)
	if err != nil {
		r.progress(ctx, id, &st, st.Progress, ai) // keep the spend of the calls that ran; fail reads it back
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
	st.Plan, st.Sources, st.Photos = &plan, res.Sources, photos
	st.Notes = res.Notes
	st.NotImported = append(st.NotImported, res.NotImported...)
	if p := strings.TrimSpace(plan.Policy); p != "" {
		docs = append(docs, "Return policy found in your product files:\n"+p)
	}
	r.progress(ctx, id, &st, ProgressPages, ai)
	st.Pages = r.draftPages(ctx, ai, req, &plan, docs, Store{Name: info.Name, Country: info.CountryCode, Currency: info.Currency}, &st)
	st.Progress = ""
	u := ai.Usage()
	st.Usage = &u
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

// ConsentedAt is when the store agreed to AI reading on a finished run; nil if it never has.
func (r *Runner) ConsentedAt(ctx context.Context, storeID string) (*time.Time, error) {
	return r.repo.AIConsentedAt(ctx, storeID)
}

// RunsLeft is how many more AI runs the store can use; a run counts once it reaches Check.
func (r *Runner) RunsLeft(ctx context.Context, storeID string) (int, error) {
	return r.repo.AIRunsLeft(ctx, storeID)
}

// SavePlan stores the seller's edits (fixes and skips) after checking them with the workbook rules.
func (r *Runner) SavePlan(ctx context.Context, tenantID, storeID string, p onboard.Plan) (*assistedonboarding.Request, error) {
	req, err := r.open(ctx, tenantID, storeID, assistedonboarding.StatusReadyToCheck)
	if err != nil {
		return nil, err
	}
	p.Issues, p.Warnings = nil, nil
	if field, msg := planTooBig(p); field != "" {
		return nil, apperrors.ValidationFailed(field, msg)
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
	if req.AI.Pages != nil && !req.AI.Pages.Decided() {
		return nil, apperrors.ValidationFailed("pages", "approve or skip each page first")
	}
	if req.AI.Pages != nil {
		if left := unfilledPages(req.AI.Pages); len(left) > 0 {
			return nil, apperrors.ValidationFailed("pages", "fill in the [brackets] first: "+strings.Join(left, ", "))
		}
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
	// The return policy is the pages step's: written only from an approved Returns page,
	// never over the store's own policy unless the seller ticks Replace.
	final.Policy = ""
	c := r.callers(*req)
	report := onboard.Apply(ctx, c, &final, onboard.Options{Images: newPhotoFS(ctx, r, req.AI.Photos, keys), PauseDiscounts: true})
	if st.Pages != nil && len(st.Pages.Pages) > 0 && report.Failed == 0 {
		for _, step := range applyPages(ctx, c, st.Pages) {
			report.Steps = append(report.Steps, &step)
			report.Failed += len(step.Failed)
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

// draftPages drafts store pages and SEO. It never fails the run: a problem leaves a note and
// an empty draft, and the seller can write pages in Settings › Pages instead.
func (r *Runner) draftPages(ctx context.Context, ai JSONer, req *assistedonboarding.Request, plan *onboard.Plan, docs []string, store Store, st *assistedonboarding.AIState) *assistedonboarding.PagesState {
	in := DraftInput{Store: store, Plan: plan, Docs: docs}
	a := req.AI.About
	for _, s := range []string{a.Description, a.ReturnsRule, a.Note} {
		if s = strings.TrimSpace(s); s != "" {
			in.Answers += s + "\n"
		}
	}
	if a.SiteURL != "" && r.site != nil {
		pages, err := r.site.FetchSite(ctx, a.SiteURL)
		if err != nil {
			st.Notes = append(st.Notes, "We could not read your website, so pages are drafted from your answers and documents only.")
		}
		in.Site = pages
	}
	c := r.callers(*req)
	if raw, err := c.Call(ctx, "GET", "branding", nil); err == nil {
		var b struct {
			Email string `json:"support_email"`
			Data  *struct {
				Email string `json:"support_email"`
			} `json:"data"`
		}
		_ = json.Unmarshal(raw, &b)
		if b.Data != nil {
			b.Email = b.Data.Email
		}
		in.Contact.Email = b.Email
	}
	drafted, err := Draft(ctx, ai, in)
	if err != nil {
		r.log.Warn("aisetup: draft pages", "request_id", req.ID, "err", err)
		return &assistedonboarding.PagesState{Error: "We could not draft your pages this time. You can write them in Settings › Pages."}
	}
	markExisting(ctx, c, drafted)
	return drafted
}

// markExisting flags drafts the store already has (a page with the slug, or a return policy).
func markExisting(ctx context.Context, c onboard.Caller, st *assistedonboarding.PagesState) {
	have := map[string]bool{}
	if raw, err := c.Call(ctx, "GET", "pages", nil); err == nil {
		for _, row := range rowsOf(raw) {
			var p struct{ Slug string }
			if json.Unmarshal(row, &p) == nil {
				have[p.Slug] = true
			}
		}
	}
	if raw, err := c.Call(ctx, "GET", "branding", nil); err == nil {
		var b struct {
			RP   string `json:"return_policy"`
			Data *struct {
				RP string `json:"return_policy"`
			} `json:"data"`
		}
		_ = json.Unmarshal(raw, &b)
		if b.Data != nil {
			b.RP = b.Data.RP
		}
		have["returns"] = strings.TrimSpace(b.RP) != ""
	}
	for i := range st.Pages {
		st.Pages[i].Exists = have[st.Pages[i].Slug]
	}
}

// SavePages stores the seller's page decisions and edits.
func (r *Runner) SavePages(ctx context.Context, tenantID, storeID string, edits []assistedonboarding.PageDraftItem) (*assistedonboarding.Request, error) {
	req, err := r.open(ctx, tenantID, storeID, assistedonboarding.StatusReadyToCheck)
	if err != nil {
		return nil, err
	}
	if req.AI.Pages == nil {
		return nil, apperrors.ValidationFailed("pages", "there are no page drafts")
	}
	merged, err := mergePages(req.AI.Pages, edits)
	if err != nil {
		return nil, err
	}
	st := req.AI
	st.Pages = merged
	ok, err := r.repo.UpdateAI(ctx, req.ID, []string{assistedonboarding.StatusReadyToCheck}, assistedonboarding.StatusReadyToCheck, st)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperrors.InvalidTransition("assisted_onboarding", req.Status, assistedonboarding.StatusReadyToCheck)
	}
	return r.repo.GetByID(ctx, req.ID)
}

// mergePages applies the seller's edits to drafts by slug. The seller sets status, title,
// body and replace; which pages exist, and where they came from, stay the server's.
func mergePages(cur *assistedonboarding.PagesState, edits []assistedonboarding.PageDraftItem) (*assistedonboarding.PagesState, error) {
	out := *cur
	out.Pages = append([]assistedonboarding.PageDraftItem(nil), cur.Pages...)
	idx := map[string]int{}
	for i, p := range out.Pages {
		idx[p.Slug] = i
	}
	for _, e := range edits {
		i, ok := idx[e.Slug]
		if !ok {
			return nil, apperrors.ValidationFailed("pages", "unknown page "+e.Slug)
		}
		switch e.Status {
		case assistedonboarding.PageDraft, assistedonboarding.PageApproved, assistedonboarding.PageSkipped:
		default:
			return nil, apperrors.ValidationFailed("pages", "page status must be draft, approved or skipped")
		}
		p := &out.Pages[i]
		p.Status, p.Replace = e.Status, e.Replace
		if e.Title != "" || e.Body != "" {
			title, body := strings.TrimSpace(e.Title), strings.TrimSpace(e.Body)
			if title == "" || body == "" || utf8.RuneCountInString(title) > maxPageTitle || utf8.RuneCountInString(body) > maxPageBody {
				return nil, apperrors.ValidationFailed("pages", "each page needs a title (up to 60 characters) and text (up to 20,000)")
			}
			p.Title, p.Body = title, body
		}
		if p.Status == assistedonboarding.PageApproved {
			if ph := placeholder.FindStringSubmatch(p.Body); ph != nil {
				return nil, apperrors.ValidationFailed("pages", fmt.Sprintf("%s still has %s: fill it in, or skip the page", p.Title, ph[1]))
			}
		}
	}
	return &out, nil
}

// placeholder is a "[fill me in]" the drafter left: letters inside brackets, not a markdown
// link "[text](url)" or a checkbox "[ ]" / "[x]".
var placeholder = regexp.MustCompile(`(\[[^\]\n]*[A-Za-z]{2}[^\]\n]*\])(?:[^(]|$)`)

// unfilledPages names approved pages still holding a placeholder; Create refuses them, so a
// page approved before this check existed cannot publish one either.
func unfilledPages(st *assistedonboarding.PagesState) []string {
	var out []string
	for _, p := range st.Pages {
		if p.Status == assistedonboarding.PageApproved {
			if ph := placeholder.FindStringSubmatch(p.Body); ph != nil {
				out = append(out, p.Title+" ("+ph[1]+")")
			}
		}
	}
	return out
}

// personalSheet spots customer and order exports by their headers. They never go to the AI
// (spec guard: no customer data); a product sheet rarely has an email or billing column.
func personalSheet(header []string) bool {
	for _, h := range header {
		h = strings.ToLower(strings.TrimSpace(h))
		switch {
		case h == "email", h == "e-mail", h == "phone", h == "customer", h == "first name", h == "last name",
			strings.HasPrefix(h, "billing "), strings.HasPrefix(h, "shipping name"), strings.HasPrefix(h, "shipping address"),
			h == "order id", h == "order number", strings.Contains(h, "accepts email"), strings.HasPrefix(h, "customer email"):
			return true
		}
	}
	return false
}
