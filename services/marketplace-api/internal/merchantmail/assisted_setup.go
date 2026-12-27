package merchantmail

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/internal/email"
)

// AssistedSetupMailer tells the owner their assisted setup is ready for review,
// or was approved because nobody answered. Same billing address as every merchant email.
type AssistedSetupMailer struct {
	db     *gorm.DB
	mail   email.Client
	admin  string // ADMIN_BASE_URL_TEMPLATE; empty omits the link
	logger *slog.Logger
}

// NewAssistedSetupMailer returns nil when there is no mail client.
func NewAssistedSetupMailer(db *gorm.DB, mail email.Client, adminURLTemplate string, logger *slog.Logger) *AssistedSetupMailer {
	if mail == nil {
		return nil
	}
	return &AssistedSetupMailer{db: db, mail: mail, admin: adminURLTemplate, logger: logger}
}

var assistedTemplates = map[string]email.TemplateID{
	assistedonboarding.MailReviewReady:  email.TemplateAssistedSetupReviewReady,
	assistedonboarding.MailAutoApproved: email.TemplateAssistedSetupAutoApproved,
	"ready_to_check":                    email.TemplateAISetupReadyToCheck,
	"setup_done":                        email.TemplateAISetupDone,
	assistedonboarding.MailSetupLink:    email.TemplateAISetupLink,
}

// MailOwner implements assistedonboarding.OwnerMailer. Best effort: failures are logged, never returned.
func (m *AssistedSetupMailer) MailOwner(ctx context.Context, kind string, r assistedonboarding.Request) {
	template, ok := assistedTemplates[kind]
	if m == nil || !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var row struct {
		Email     *string
		StoreName string
		Slug      string
	}
	err := m.db.WithContext(ctx).Raw(`
		SELECT sub.email, s.name AS store_name, s.slug
		FROM stores s
		LEFT JOIN store_subscriptions sub ON sub.store_id = s.id
		WHERE s.id = ? AND s.tenant_id = ?
		LIMIT 1`, r.StoreID, r.TenantID).Scan(&row).Error
	if err != nil || row.Email == nil || strings.TrimSpace(*row.Email) == "" {
		m.warn("owner not found", r)
		return
	}
	data := map[string]any{
		"store_id":        r.StoreID,
		"tenant_id":       r.TenantID,
		"store_name":      row.StoreName,
		"review_url":      "",
		"auto_approve_on": "",
	}
	if at := r.AutoApproveAt(); at != nil {
		data["auto_approve_on"] = at.UTC().Format("2 January 2006")
	}
	if m.admin != "" && row.Slug != "" {
		data["review_url"] = strings.ReplaceAll(m.admin, "{slug}", row.Slug) + "/support/assisted-setup"
	}
	if err := m.mail.Send(ctx, template, *row.Email, data); err != nil {
		m.warn("send failed", r)
	}
}

func (m *AssistedSetupMailer) warn(msg string, r assistedonboarding.Request) {
	if m.logger != nil {
		m.logger.Warn("assisted setup email: "+msg, "store_id", r.StoreID, "request_id", r.ID)
	}
}
