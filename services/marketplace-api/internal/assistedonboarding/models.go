// Package assistedonboarding lets a merchant hand Mark8ly their catalogue
// data and images so staff can set the store up for them.
package assistedonboarding

import "time"

const (
	StatusDraft      = "draft"
	StatusRequested  = "requested"
	StatusInProgress = "in_progress"
	// StatusReadyForReview waits for the owner to approve or ask for changes.
	StatusReadyForReview = "ready_for_review"
	// StatusChangesRequested is back with staff, who keep file access.
	StatusChangesRequested = "changes_requested"
	StatusCompleted        = "completed"

	// AI run states: reading (read and map) → ready_to_check → creating → completed.
	// failed is retryable in place; abandoned closes a run left idle for AbandonDays.
	StatusReading      = "reading"
	StatusReadyToCheck = "ready_to_check"
	StatusCreating     = "creating"
	StatusFailed       = "failed"
	StatusAbandoned    = "abandoned"
)

// Kind of request: an AI run the seller drives, or a staff ("ask a person") request.
const (
	KindAI    = "ai"
	KindStaff = "staff"
)

// Owner review rules: two rounds of changes, then approve or contact support;
// an unanswered review is approved automatically.
const (
	MaxChangeRounds    = 2
	MaxChangeNoteRunes = 500
	AutoApproveDays    = 7
)

// ChangeRequest is one owner note asking staff for changes.
type ChangeRequest struct {
	Note string    `json:"note"`
	At   time.Time `json:"at"`
}

// Request is one assistance request: an AI run or a staff request. A store has
// at most one open request and at most one staff request.
type Request struct {
	ID              string     `gorm:"primaryKey;column:id;type:uuid;default:gen_random_uuid()" json:"id"`
	TenantID        string     `gorm:"column:tenant_id;type:uuid;not null" json:"tenant_id"`
	StoreID         string     `gorm:"column:store_id;type:uuid;not null" json:"store_id"`
	RequestedBy     string     `gorm:"column:requested_by;not null" json:"requested_by"`
	Status          string     `gorm:"column:status;not null;default:draft" json:"status"`
	Kind            string     `gorm:"column:kind;not null;default:ai" json:"kind"`
	AI              AIState    `gorm:"column:ai_state;type:jsonb;serializer:json;not null;default:'{}'" json:"ai"`
	MerchantNote    string     `gorm:"column:merchant_note;not null;default:''" json:"merchant_note"`
	StaffNote       string     `gorm:"column:staff_note;not null;default:''" json:"staff_note"`
	Assignee        string     `gorm:"column:assignee;not null;default:''" json:"assignee"`
	TemplateVersion string     `gorm:"column:template_version;not null;default:''" json:"template_version"`
	RequestedAt     *time.Time `gorm:"column:requested_at" json:"requested_at,omitempty"`
	SlackNotifiedAt *time.Time `gorm:"column:slack_notified_at" json:"slack_notified_at,omitempty"`
	ConsentAt       *time.Time `gorm:"column:consent_at" json:"consent_at,omitempty"`
	ConsentBy       string     `gorm:"column:consent_by;not null;default:''" json:"consent_by"`
	ConsentVersion  string     `gorm:"column:consent_version;not null;default:''" json:"consent_version"`
	CompletedAt     *time.Time `gorm:"column:completed_at" json:"completed_at,omitempty"`
	// ReviewRequestedAt is when staff last sent the setup for the owner's review.
	ReviewRequestedAt *time.Time      `gorm:"column:review_requested_at" json:"review_requested_at,omitempty"`
	ChangeRequests    []ChangeRequest `gorm:"column:change_requests;type:jsonb;serializer:json;not null;default:'[]'" json:"change_requests"`
	ArchivedAt        *time.Time      `gorm:"column:archived_at" json:"archived_at,omitempty"`
	PurgedAt          *time.Time      `gorm:"column:purged_at" json:"purged_at,omitempty"`
	CreatedAt         time.Time       `gorm:"column:created_at;not null;default:now()" json:"created_at"`
	UpdatedAt         time.Time       `gorm:"column:updated_at;not null;default:now()" json:"updated_at"`
}

func (Request) TableName() string { return "assisted_onboarding_requests" }

// AutoApproveAt is when an unanswered review completes by itself; nil outside review.
func (r *Request) AutoApproveAt() *time.Time {
	if r.Status != StatusReadyForReview || r.ReviewRequestedAt == nil {
		return nil
	}
	at := r.ReviewRequestedAt.AddDate(0, 0, AutoApproveDays)
	return &at
}

// File is one object the merchant uploaded, addressed by its relative path.
type File struct {
	ID           string     `gorm:"primaryKey;column:id;type:uuid;default:gen_random_uuid()" json:"id"`
	RequestID    string     `gorm:"column:request_id;type:uuid;not null" json:"request_id"`
	RelativePath string     `gorm:"column:relative_path;not null" json:"relative_path"`
	StorageKey   string     `gorm:"column:storage_key;not null" json:"-"`
	ContentType  string     `gorm:"column:content_type;not null" json:"content_type"`
	SizeBytes    int64      `gorm:"column:size_bytes;not null;default:0" json:"size_bytes"`
	UploadedAt   *time.Time `gorm:"column:uploaded_at" json:"uploaded_at,omitempty"`
	CreatedAt    time.Time  `gorm:"column:created_at;not null;default:now()" json:"created_at"`
}

func (File) TableName() string { return "assisted_onboarding_files" }

// Summary is a request row as the operator queue shows it.
type Summary struct {
	Request
	StoreName     string `json:"store_name"`
	StoreSlug     string `json:"store_slug"`
	CountryCode   string `json:"country_code"`
	UploadedFiles int    `json:"uploaded_files"`
}
