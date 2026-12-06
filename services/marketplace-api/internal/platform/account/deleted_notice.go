package account

import (
	"context"
	"strings"
	"time"
)

// TenantDeletedNoticeOutboxKind is the operator Slack notice for a merchant
// self-serve delete. The value predates the move off Rocket.Chat; it stays so
// queued rows still drain.
const TenantDeletedNoticeOutboxKind = "rocketchat.tenant_deleted"

// tenantCounter is the subset of marketplaceapi.VendorClient that reports
// what a tenant's purge would delete, per table, without deleting anything.
type tenantCounter interface {
	CountTenant(ctx context.Context, tenantID string, storeIDs []string) (map[string]int64, error)
}

// deletedNotice is captured BEFORE the teardown: the purge hard-deletes every
// tenant row, audit_logs included, so nothing can answer "what had they
// built?" afterwards. Counts is nil when the pre-delete count failed — the
// delete must never wait on, or fail because of, an operator notice.
type deletedNotice struct {
	TenantID   string           `json:"tenant_id"`
	Name       string           `json:"name"`
	OwnerEmail string           `json:"owner_email"`
	StoreSlugs []string         `json:"store_slugs"`
	SignedUpAt time.Time        `json:"signed_up_at"`
	DeletedAt  time.Time        `json:"deleted_at"`
	Counts     map[string]int64 `json:"counts,omitempty"`
	// Reason and ReasonDetail are the merchant's optional exit answer.
	Reason       string `json:"reason,omitempty"`
	ReasonDetail string `json:"reason_detail,omitempty"`
}

// exitReasonLabels are the one-tap answers the admin offers on the delete
// step. The codes are the wire contract with apps/admin.
var exitReasonLabels = map[string]string{
	"no_orders":      "Not getting orders",
	"too_much_setup": "Too much setup",
	"price":          "Price",
	"other_platform": "Using another platform",
	"just_testing":   "Just testing",
	"other":          "Other",
}

// ExitReason is the merchant's optional answer to "why are you leaving?".
type ExitReason struct {
	Code   string
	Detail string
}

// NewExitReason keeps only a known code and at most 500 runes of free text,
// so an unexpected answer is dropped rather than failing the delete.
func NewExitReason(code, detail string) ExitReason {
	if _, ok := exitReasonLabels[code]; !ok {
		code = ""
	}
	d := []rune(strings.TrimSpace(detail))
	if len(d) > 500 {
		d = d[:500]
	}
	return ExitReason{Code: code, Detail: string(d)}
}

func utc(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
