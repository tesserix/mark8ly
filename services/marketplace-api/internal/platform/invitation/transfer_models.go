package invitation

import "time"

// OwnershipTransfer is one attempt by a tenant's owner to hand the tenant
// to one of its admins (#1699). See migration 000028.
type OwnershipTransfer struct {
	ID            string     `gorm:"primaryKey;column:id;type:uuid;default:gen_random_uuid()" json:"id"`
	TenantID      string     `gorm:"column:tenant_id;type:uuid;not null"                      json:"tenant_id"`
	FromUserID    string     `gorm:"column:from_user_id;not null"                             json:"-"`
	FromEmail     string     `gorm:"column:from_email;not null"                               json:"from_email"`
	ToUserID      string     `gorm:"column:to_user_id;not null"                               json:"-"`
	ToEmail       string     `gorm:"column:to_email;not null"                                 json:"to_email"`
	Status        string     `gorm:"column:status;not null"                                   json:"status"`
	CodeHash      string     `gorm:"column:code_hash;not null"                                json:"-"`
	CodeAttempts  int        `gorm:"column:code_attempts;not null;default:0"                  json:"-"`
	CodeExpiresAt time.Time  `gorm:"column:code_expires_at;not null"                          json:"-"`
	TokenHash     *string    `gorm:"column:token_hash"                                        json:"-"`
	ExpiresAt     *time.Time `gorm:"column:expires_at"                                        json:"expires_at,omitempty"`
	CreatedAt     time.Time  `gorm:"column:created_at;not null;default:now()"                 json:"created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at;not null;default:now()"                 json:"updated_at"`
	DecidedAt     *time.Time `gorm:"column:decided_at"                                        json:"decided_at,omitempty"`
}

// TableName overrides GORM's default pluralization.
func (OwnershipTransfer) TableName() string { return "ownership_transfers" }

// Transfer statuses match the CHECK constraint in migration 000028.
const (
	TransferAwaitingCode = "awaiting_code"
	TransferPending      = "pending"
	TransferAccepted     = "accepted"
	TransferCancelled    = "cancelled"
	TransferExpired      = "expired"
)
