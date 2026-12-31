package invitation

import (
	"context"
	"log/slog"

	"gorm.io/gorm"
)

// teamNotice is one admin-bell entry about the store's team. Fixed text
// only: the bell is shared by every teammate, staff included, so it names
// no one; Settings › Team has the detail for those allowed to see it.
type teamNotice struct{ title, message string }

var (
	noticeTransferAccepted  = teamNotice{"Store ownership changed", "This store has a new owner. See Settings → Team."}
	noticeTransferCancelled = teamNotice{"Ownership transfer cancelled", "The pending ownership transfer was cancelled. Nothing changed."}
	noticeTransferExpired   = teamNotice{"Ownership transfer expired", "The new owner didn't accept in time. Nothing changed."}
	noticeCoOwnerAdded      = teamNotice{"New co-owner", "This store has a new co-owner. See Settings → Team."}
	noticeCoOwnerRemoved    = teamNotice{"Co-owner removed", "A co-owner is now an admin. See Settings → Team."}
)

// insertTeamNotice adds n to the admin bell of every store in the tenant.
// The bell reads public.notifications; this half connects with
// search_path=platform, so the table is qualified and stores is the
// platform one, the source of truth for which stores a tenant has.
func insertTeamNotice(ctx context.Context, db *gorm.DB, tenantID string, n teamNotice) error {
	return db.WithContext(ctx).Exec(`
		INSERT INTO public.notifications (tenant_id, store_id, type, title, message, resource_type)
		SELECT tenant_id, id, 'system_alert', ?, ?, 'team' FROM stores WHERE tenant_id = ?`,
		n.title, n.message, tenantID).Error
}

// transferNotice posts n. Inside tx it fails the caller; outside it is
// best effort, logged, since the email already went.
func (s *Service) transferNotice(ctx context.Context, tx *gorm.DB, tenantID string, n teamNotice) error {
	if s.teamNotice == nil {
		return nil
	}
	err := s.teamNotice(ctx, tx, tenantID, n)
	if err != nil && tx == nil {
		slog.WarnContext(ctx, "ownership transfer: team notice failed", "tenant_id", tenantID, "err", err)
		return nil
	}
	return err
}
