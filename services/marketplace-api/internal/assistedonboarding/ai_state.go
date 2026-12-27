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
	MaxAIRunsPerDay = 3
	MaxProducts     = 500
	MaxDataBytes    = 20 << 20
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
}

// PagesState holds the Pages & SEO drafts and the seller's decisions (phase 3).
type PagesState struct{}
