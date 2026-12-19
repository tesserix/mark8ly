// Package assistedonboarding lets a merchant hand Mark8ly their catalogue
// data and images so staff can set the store up for them.
package assistedonboarding

import "time"

const (
	StatusDraft      = "draft"
	StatusRequested  = "requested"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
)

// Request is one store's single assistance request.
type Request struct {
	ID              string     `gorm:"primaryKey;column:id;type:uuid;default:gen_random_uuid()" json:"id"`
	TenantID        string     `gorm:"column:tenant_id;type:uuid;not null" json:"tenant_id"`
	StoreID         string     `gorm:"column:store_id;type:uuid;not null" json:"store_id"`
	RequestedBy     string     `gorm:"column:requested_by;not null" json:"requested_by"`
	Status          string     `gorm:"column:status;not null;default:draft" json:"status"`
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
	ArchivedAt      *time.Time `gorm:"column:archived_at" json:"archived_at,omitempty"`
	PurgedAt        *time.Time `gorm:"column:purged_at" json:"purged_at,omitempty"`
	CreatedAt       time.Time  `gorm:"column:created_at;not null;default:now()" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;not null;default:now()" json:"updated_at"`
}

func (Request) TableName() string { return "assisted_onboarding_requests" }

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
