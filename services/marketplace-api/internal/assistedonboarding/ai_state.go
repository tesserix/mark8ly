package assistedonboarding

import (
	"errors"
	"time"

	"github.com/mark8ly/onboard"
)

// ErrAlreadyAsked: a store can ask a person to set it up only once.
var ErrAlreadyAsked = errors.New("assistedonboarding: this store has already asked a person")

// AIConsentVersion is the consent text for AI runs (files read with AI through Mark8ly's gateway).
const AIConsentVersion = "2026-12-ai"

// AI run limits.
const (
	// A store gets MaxAIRunsPerStore runs for life, counted once a run reaches Check; staff can grant more.
	MaxAIRunsPerStore = 3
	// Attempts, counted or not (a file we cannot read, a retry), are capped per day so failures cannot loop.
	MaxAIAttemptsPerDay = 5
	// Per tenant too: archiving a store and opening another must not reset the AI budget.
	MaxTenantAIRunsPerDay = 10
	MaxProducts           = 500
	MaxDataBytes          = 20 << 20
	// StuckAfter is well past the longest stage (15 minutes); older reading/creating runs were cut off.
	StuckAfter  = 30 * time.Minute
	AbandonDays = 7
)

// About is what the seller tells us about their business, all optional.
type About struct {
	SiteURL     string `json:"site_url,omitempty"`
	ReturnsRule string `json:"returns_rule,omitempty"`
	Description string `json:"description,omitempty"`
	Note        string `json:"note,omitempty"`
}

// Source is where a mapped product came from in the seller's files.
type Source struct {
	File  string `json:"file"`
	Sheet string `json:"sheet"`
	Row   int    `json:"row"`
}

// Skipped is something in the seller's files that was not imported, and why.
type Skipped struct {
	What   string `json:"what"`
	Reason string `json:"reason"`
	File   string `json:"file,omitempty"`
}

// AIState is everything an AI run keeps between steps: the seller's answers, the
// checked plan (with the seller's edits applied), and what Create did.
type AIState struct {
	About       About               `json:"about"`
	Plan        *onboard.Plan       `json:"plan,omitempty"`
	Sources     map[string]Source   `json:"sources,omitempty"`
	Notes       []string            `json:"notes,omitempty"`
	NotImported []Skipped           `json:"not_imported,omitempty"`
	Photos      map[string][]string `json:"photos,omitempty"`
	Report      *onboard.Report     `json:"report,omitempty"`
	Error       string              `json:"error,omitempty"`
	Progress    string              `json:"progress,omitempty"`
	// Retries counts restarts of a failed run; each counts toward the daily limit.
	Retries int         `json:"retries,omitempty"`
	Pages   *PagesState `json:"pages,omitempty"`
	// Usage is what reading the files cost in AI calls (all attempts of this run); staff only.
	Usage *AIUsage `json:"usage,omitempty"`
}

// AIUsageTotals is AI setup spend across all stores since a time, for the staff console.
type AIUsageTotals struct {
	Since  time.Time `json:"since"`
	Runs   int       `json:"runs"`
	Stores int       `json:"stores"`
	AIUsage
}

// AIUsage counts a run's gateway calls; USD is an estimate at list prices.
type AIUsage struct {
	Calls        int     `json:"calls"`
	InputTokens  int     `json:"input_tokens"`
	OutputTokens int     `json:"output_tokens"`
	USD          float64 `json:"usd"`
}

// Page decisions.
const (
	PageDraft    = "draft"
	PageApproved = "approved"
	PageSkipped  = "skipped"
)

// PageDraftItem is one store page: an AI draft (or, for contact, built from store details).
type PageDraftItem struct {
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Status string `json:"status"`
	// Exists: the store already has this page (or a return policy); it is kept unless Replace.
	Exists  bool   `json:"exists,omitempty"`
	Replace bool   `json:"replace,omitempty"`
	Source  string `json:"source"` // "ai" or "store"
}

// SEODraft is a search title (≤ 60) and description (≤ 155).
type SEODraft struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// PagesState holds the Pages & SEO drafts and the seller's decisions.
type PagesState struct {
	Pages      []PageDraftItem     `json:"pages"`
	StoreSEO   SEODraft            `json:"store_seo"`
	ProductSEO map[string]SEODraft `json:"product_seo,omitempty"`
	Error      string              `json:"error,omitempty"`
}

// Decided reports whether every page is approved or skipped.
func (p *PagesState) Decided() bool {
	for _, pg := range p.Pages {
		if pg.Status != PageApproved && pg.Status != PageSkipped {
			return false
		}
	}
	return true
}
