package invitation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/platform/audit"
	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
	"github.com/mark8ly/marketplace-api/internal/platform/tenant"
)

// Co-owners (#1565). A co-owner is an accepted tenant-level member labelled
// "owner" with an owner role grant. The primary owner stays
// tenants.owner_user_id, keeps billing and store deletion, and can't be
// removed here. Any owner adds or removes a co-owner by entering a code
// emailed to them; nothing changes until the code is right.
const maxCoOwners = 2 // plus the primary: three owners in total

// OwnerChange is one co-owner grant or revocation awaiting its code. See
// migration 000030.
type OwnerChange struct {
	ID            string     `gorm:"primaryKey;column:id;type:uuid;default:gen_random_uuid()"`
	TenantID      string     `gorm:"column:tenant_id;type:uuid;not null"`
	Action        string     `gorm:"column:action;not null"`
	ActorUserID   string     `gorm:"column:actor_user_id;not null"`
	ActorEmail    string     `gorm:"column:actor_email;not null"`
	TargetUserID  string     `gorm:"column:target_user_id;not null"`
	TargetEmail   string     `gorm:"column:target_email;not null"`
	Status        string     `gorm:"column:status;not null"`
	CodeHash      string     `gorm:"column:code_hash;not null"`
	CodeAttempts  int        `gorm:"column:code_attempts;not null;default:0"`
	CodeExpiresAt time.Time  `gorm:"column:code_expires_at;not null"`
	CreatedAt     time.Time  `gorm:"column:created_at;not null;default:now()"`
	UpdatedAt     time.Time  `gorm:"column:updated_at;not null;default:now()"`
	DecidedAt     *time.Time `gorm:"column:decided_at"`
}

// TableName overrides GORM's default pluralization.
func (OwnerChange) TableName() string { return "owner_changes" }

const (
	OwnerChangeGrant        = "grant"
	OwnerChangeRevoke       = "revoke"
	OwnerChangeAwaitingCode = "awaiting_code"
	OwnerChangeDone         = "done"
	OwnerChangeCancelled    = "cancelled"
)

// OwnerChangeRepository stores co-owner changes awaiting a code.
type OwnerChangeRepository interface {
	Create(ctx context.Context, c *OwnerChange) error
	Active(ctx context.Context, tenantID string) (*OwnerChange, error)
	// BumpAttempts counts one code attempt and returns the new total.
	BumpAttempts(ctx context.Context, id string) (int, error)
	// Save writes the row only while it is still in status from.
	Save(ctx context.Context, c *OwnerChange, from string) error
}

func errNoOwnerChange() error {
	return apperrors.New(http.StatusGone, "no_owner_change", "there is no co-owner change waiting for a code")
}

func errTooManyOwners() error {
	return apperrors.New(http.StatusUnprocessableEntity, "too_many_owners", "a store can have at most three owners")
}

func (s *Service) requireOwnerChanges() error {
	if s.ownerChangeRepo == nil {
		return apperrors.New(http.StatusServiceUnavailable, "coowners_unavailable", "co-owners are not available")
	}
	return nil
}

// StartOwnerChange emails the acting owner a code to make targetEmail a
// co-owner (grant) or to remove them as one (revoke). A co-owner may revoke
// themselves to step down. A newer start replaces one still awaiting a code.
func (s *Service) StartOwnerChange(ctx context.Context, tenantID, actorUID, action, targetEmail string) error {
	if err := s.requireOwnerChanges(); err != nil {
		return err
	}
	targetEmail = strings.ToLower(strings.TrimSpace(targetEmail))
	if tenantID == "" || actorUID == "" || !strings.Contains(targetEmail, "@") ||
		(action != OwnerChangeGrant && action != OwnerChangeRevoke) {
		return apperrors.BadRequest("invalid_input", "tenant id, uid, a valid email and grant or revoke are required")
	}
	t, err := s.requireOwner(ctx, tenantID, actorUID)
	if err != nil {
		return err
	}
	if strings.EqualFold(targetEmail, t.OwnerEmail) {
		return apperrors.New(http.StatusUnprocessableEntity, "target_is_primary",
			"the main owner can't be changed here; transfer ownership instead")
	}
	actorEmail, err := s.ownerEmail(ctx, t, actorUID)
	if err != nil {
		return err
	}
	inv, err := s.repo.FindAcceptedByEmail(ctx, tenantID, targetEmail)
	if statusOf(err) == http.StatusNotFound {
		inv, err = nil, nil
	}
	if err != nil {
		return err
	}
	ok := inv != nil && inv.StoreID == nil && inv.AcceptedByUserID != nil && *inv.AcceptedByUserID != ""
	switch action {
	case OwnerChangeGrant:
		if !ok || !strings.EqualFold(inv.Role, string(authz.RoleAdmin)) {
			return apperrors.New(http.StatusUnprocessableEntity, "target_not_admin",
				"only an admin who has accepted their invitation can become a co-owner")
		}
		if role, rerr := s.fga.GetRole(ctx, *inv.AcceptedByUserID, tenantID); rerr != nil || role != authz.RoleAdmin {
			return apperrors.New(http.StatusUnprocessableEntity, "target_not_admin",
				"only an admin who has accepted their invitation can become a co-owner")
		}
		n, err := s.countCoOwners(ctx, t)
		if err != nil {
			return err
		}
		if n >= maxCoOwners {
			return errTooManyOwners()
		}
	case OwnerChangeRevoke:
		if !ok || !strings.EqualFold(inv.Role, string(authz.RoleOwner)) {
			return apperrors.New(http.StatusUnprocessableEntity, "target_not_coowner", "this teammate is not a co-owner")
		}
	}

	if prev, err := s.ownerChangeRepo.Active(ctx, tenantID); err != nil {
		return err
	} else if prev != nil {
		s.cancelOwnerChange(ctx, prev, "superseded")
	}
	code, codeHash, err := newTransferCode()
	if err != nil {
		return apperrors.Wrap(err, 500, "code_generation_failed", "could not create a confirmation code")
	}
	now := s.now()
	oc := &OwnerChange{
		TenantID: tenantID, Action: action, ActorUserID: actorUID, ActorEmail: actorEmail,
		TargetUserID: *inv.AcceptedByUserID, TargetEmail: targetEmail, Status: OwnerChangeAwaitingCode,
		CodeHash: codeHash, CodeExpiresAt: now.Add(transferCodeTTL), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.ownerChangeRepo.Create(ctx, oc); err != nil {
		return err
	}
	s.sendCoOwnerEmail(ctx, "coowner_code", actorEmail, tenantID, notification.CoOwnerVars{
		StoreName: t.Name, TargetEmail: targetEmail, Added: action == OwnerChangeGrant, Code: code,
	})
	return nil
}

// ConfirmOwnerChange checks the code and, if it matches, applies the change.
func (s *Service) ConfirmOwnerChange(ctx context.Context, tenantID, actorUID, code string) (*OwnerChange, error) {
	if err := s.requireOwnerChanges(); err != nil {
		return nil, err
	}
	t, err := s.requireOwner(ctx, tenantID, actorUID)
	if err != nil {
		return nil, err
	}
	oc, err := s.ownerChangeRepo.Active(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if oc == nil || oc.ActorUserID != actorUID {
		return nil, errNoOwnerChange()
	}
	now := s.now()
	if now.After(oc.CodeExpiresAt) {
		return nil, apperrors.New(http.StatusUnprocessableEntity, "code_expired", "this code has expired; start again")
	}
	// Count the attempt before comparing, as for transfers.
	attempts, err := s.ownerChangeRepo.BumpAttempts(ctx, oc.ID)
	if err != nil {
		return nil, err
	}
	oc.CodeAttempts = attempts
	tooMany := func() error {
		s.cancelOwnerChange(ctx, oc, "too_many_attempts")
		return apperrors.New(http.StatusTooManyRequests, "too_many_attempts", "too many wrong codes; the change was cancelled")
	}
	if attempts > transferMaxAttempts {
		return nil, tooMany()
	}
	if bcrypt.CompareHashAndPassword([]byte(oc.CodeHash), []byte(strings.TrimSpace(code))) != nil {
		if attempts >= transferMaxAttempts {
			return nil, tooMany()
		}
		return nil, apperrors.New(http.StatusUnprocessableEntity, "code_invalid", "that code is not right")
	}

	// The target may have become the main owner since the start.
	if oc.TargetUserID == t.OwnerUserID || strings.EqualFold(oc.TargetEmail, t.OwnerEmail) {
		s.cancelOwnerChange(ctx, oc, "target_is_primary")
		return nil, apperrors.New(http.StatusUnprocessableEntity, "target_is_primary",
			"the main owner can't be changed here; transfer ownership instead")
	}

	// Claim the row first so a second confirm can't apply it twice.
	oc.Status, oc.DecidedAt, oc.UpdatedAt = OwnerChangeDone, &now, now
	if err := s.ownerChangeRepo.Save(ctx, oc, OwnerChangeAwaitingCode); err != nil {
		return nil, err
	}
	if oc.Action == OwnerChangeGrant {
		err = s.applyGrant(ctx, t, oc)
	} else {
		err = s.applyRevoke(ctx, t, oc)
	}
	if err != nil {
		return nil, err
	}

	added := oc.Action == OwnerChangeGrant
	n := noticeCoOwnerRemoved
	action := "owner.coowner_removed"
	if added {
		n, action = noticeCoOwnerAdded, "owner.coowner_added"
	}
	s.transferNotice(ctx, nil, tenantID, n)
	vars := notification.CoOwnerVars{StoreName: t.Name, TargetEmail: oc.TargetEmail, ActorEmail: oc.ActorEmail, Added: added}
	for _, to := range s.coOwnerRecipients(ctx, t, oc) {
		s.sendCoOwnerEmail(ctx, "coowner_changed", to, tenantID, vars)
	}
	s.auditEmit(audit.Event{
		TenantID: tenantID, Action: action, ResourceType: "staff_member", ResourceID: oc.TargetUserID,
		Severity: "warning", ActorType: "user", ActorUserID: actorUID,
		Metadata: map[string]any{"target_email": oc.TargetEmail},
	})
	return oc, nil
}

// applyGrant relabels the member under the tenant lock (which enforces the
// cap), then grants the owner role. A failed grant puts the label back.
func (s *Service) applyGrant(ctx context.Context, t *tenant.Tenant, oc *OwnerChange) error {
	if err := s.repo.SetOwnerLabel(ctx, t.ID, oc.TargetEmail, "admin", "owner", t.OwnerEmail, maxCoOwners); err != nil {
		return err
	}
	for _, k := range s.roleKeys(oc.TargetUserID, oc.TargetEmail) {
		if err := s.fga.WriteOwnership(ctx, k, t.ID); err != nil {
			// Undo any key already written, so the label and role agree.
			for _, w := range []string{oc.TargetUserID, oc.TargetEmail} {
				if derr := s.fga.DeleteTuple(ctx, w, string(authz.RoleOwner), t.ID); derr != nil {
					slog.ErrorContext(ctx, "co-owner: owner rollback failed", "tenant_id", t.ID, "err", derr)
				}
			}
			if rerr := s.repo.SetOwnerLabel(ctx, t.ID, oc.TargetEmail, "owner", "admin", t.OwnerEmail, maxCoOwners); rerr != nil {
				slog.ErrorContext(ctx, "co-owner: label rollback failed", "tenant_id", t.ID, "err", rerr)
			}
			return apperrors.Wrap(err, 500, "authz_write_failed", "could not grant the owner role")
		}
	}
	return nil
}

// applyRevoke grants admin before revoking owner, so the member is never
// left with no role, then relabels them.
func (s *Service) applyRevoke(ctx context.Context, t *tenant.Tenant, oc *OwnerChange) error {
	for _, k := range s.roleKeys(oc.TargetUserID, oc.TargetEmail) {
		if err := s.fga.WriteRole(ctx, k, authz.RoleAdmin, t.ID); err != nil {
			return apperrors.Wrap(err, 500, "authz_write_failed", "could not grant the admin role")
		}
	}
	// Owner may be held under either key whatever the identity path.
	for _, k := range []string{oc.TargetUserID, oc.TargetEmail} {
		if err := s.fga.DeleteTuple(ctx, k, string(authz.RoleOwner), t.ID); err != nil {
			return apperrors.Wrap(err, 500, "authz_write_failed", "could not remove the owner role")
		}
	}
	return s.repo.SetOwnerLabel(ctx, t.ID, oc.TargetEmail, "owner", "admin", t.OwnerEmail, maxCoOwners)
}

// roleKeys are the subjects a member's role is written under: uid, plus the
// email on the Zitadel path (see Accept).
func (s *Service) roleKeys(uid, email string) []string {
	if s.provisioner != nil {
		return []string{uid, email}
	}
	return []string{uid}
}

func (s *Service) cancelOwnerChange(ctx context.Context, oc *OwnerChange, reason string) {
	now := s.now()
	oc.Status, oc.DecidedAt, oc.UpdatedAt = OwnerChangeCancelled, &now, now
	if err := s.ownerChangeRepo.Save(ctx, oc, OwnerChangeAwaitingCode); err != nil && appErrCode(err) != "no_owner_change" {
		slog.WarnContext(ctx, "co-owner: cancel failed", "tenant_id", oc.TenantID, "reason", reason, "err", err)
	}
}

// ownerEmail is the email of an owner: the tenant's for the primary, the
// accepted invitation's for a co-owner.
func (s *Service) ownerEmail(ctx context.Context, t *tenant.Tenant, uid string) (string, error) {
	if uid == t.OwnerUserID {
		return strings.ToLower(t.OwnerEmail), nil
	}
	rows, err := s.repo.ListAcceptedByTenant(ctx, t.ID)
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		if r.AcceptedByUserID != nil && *r.AcceptedByUserID == uid && r.StoreID == nil {
			return strings.ToLower(r.Email), nil
		}
	}
	return "", apperrors.New(http.StatusConflict, "owner_email_unknown", "we couldn't find your email on this store's team")
}

// owners lists every owner's email, primary first.
func (s *Service) owners(ctx context.Context, t *tenant.Tenant) ([]string, error) {
	rows, err := s.repo.ListAcceptedByTenant(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	out := []string{strings.ToLower(t.OwnerEmail)}
	for _, r := range rows {
		if r.StoreID == nil && strings.EqualFold(r.Role, "owner") && !strings.EqualFold(r.Email, t.OwnerEmail) {
			out = append(out, strings.ToLower(r.Email))
		}
	}
	return out, nil
}

func (s *Service) countCoOwners(ctx context.Context, t *tenant.Tenant) (int, error) {
	o, err := s.owners(ctx, t)
	return len(o) - 1, err
}

// coOwnerRecipients: the target, plus every other owner, minus the actor.
func (s *Service) coOwnerRecipients(ctx context.Context, t *tenant.Tenant, oc *OwnerChange) []string {
	seen := map[string]bool{strings.ToLower(oc.ActorEmail): true}
	out := []string{}
	add := func(e string) {
		if e = strings.ToLower(e); !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	add(oc.TargetEmail)
	owners, err := s.owners(ctx, t)
	if err != nil {
		slog.WarnContext(ctx, "co-owner: list owners for notice failed", "tenant_id", t.ID, "err", err)
	}
	for _, e := range owners {
		add(e)
	}
	return out
}

func (s *Service) sendCoOwnerEmail(ctx context.Context, key, to, tenantID string, vars notification.CoOwnerVars) {
	if s.sender == nil {
		return
	}
	vars.SupportEmail = s.supportEmail
	var (
		msg notification.Email
		err error
	)
	if s.loader != nil {
		msg, err = s.loader.Render(ctx, key, to, s.emailFrom, tenantID, vars)
	} else {
		msg, err = notification.RenderEmbedded(key, to, s.emailFrom, tenantID, vars)
	}
	if err == nil {
		err = s.sender.Send(ctx, msg)
	}
	if err != nil {
		slog.WarnContext(ctx, "co-owner: email failed", "template", key, "tenant_id", tenantID, "err", err)
	}
}

func statusOf(err error) int {
	if ae, ok := apperrors.As(err); ok {
		return ae.Status
	}
	return 0
}

// --- gorm ---------------------------------------------------------------

type gormOwnerChangeRepository struct{ db *gorm.DB }

// NewOwnerChangeRepository returns the gorm-backed OwnerChangeRepository.
func NewOwnerChangeRepository(db *gorm.DB) OwnerChangeRepository {
	return &gormOwnerChangeRepository{db: db}
}

func (r *gormOwnerChangeRepository) Create(ctx context.Context, c *OwnerChange) error {
	if err := r.db.WithContext(ctx).Create(c).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "owner_changes_one_active") {
			return apperrors.Conflict("owner_change_active", "a co-owner change is already waiting for its code")
		}
		return fmt.Errorf("owner change: create: %w", err)
	}
	return nil
}

func (r *gormOwnerChangeRepository) Active(ctx context.Context, tenantID string) (*OwnerChange, error) {
	var c OwnerChange
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND status = ?", tenantID, OwnerChangeAwaitingCode).First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("owner change: active: %w", err)
	}
	return &c, nil
}

func (r *gormOwnerChangeRepository) BumpAttempts(ctx context.Context, id string) (int, error) {
	var n int
	res := r.db.WithContext(ctx).Raw(
		`UPDATE owner_changes SET code_attempts = code_attempts + 1, updated_at = NOW()
		 WHERE id = ? AND status = ? RETURNING code_attempts`, id, OwnerChangeAwaitingCode).Scan(&n)
	if res.Error != nil {
		return 0, fmt.Errorf("owner change: bump attempts: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return 0, errNoOwnerChange()
	}
	return n, nil
}

func (r *gormOwnerChangeRepository) Save(ctx context.Context, c *OwnerChange, from string) error {
	res := r.db.WithContext(ctx).Model(&OwnerChange{}).Where("id = ? AND status = ?", c.ID, from).
		Updates(map[string]any{"status": c.Status, "decided_at": c.DecidedAt, "updated_at": c.UpdatedAt})
	if res.Error != nil {
		return fmt.Errorf("owner change: save: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return errNoOwnerChange()
	}
	return nil
}

// SetOwnerLabel relabels one accepted tenant-level member from -> to while
// holding the tenant row lock. Moving to "owner" refuses when the tenant
// already has maxCoOwners co-owners, so two grants at once can't pass the cap.
func (r *gormRepository) SetOwnerLabel(ctx context.Context, tenantID, email, from, to, primaryEmail string, maxCoOwners int) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT 1 FROM tenants WHERE id = ? FOR UPDATE", tenantID).Error; err != nil {
			return fmt.Errorf("invitation: lock tenant: %w", err)
		}
		if to == "owner" {
			var n int64
			if err := tx.Model(&Invitation{}).
				Where("tenant_id = ? AND status = ? AND store_id IS NULL AND role = 'owner' AND LOWER(email) <> LOWER(?)",
					tenantID, StatusAccepted, primaryEmail).
				Count(&n).Error; err != nil {
				return fmt.Errorf("invitation: count co-owners: %w", err)
			}
			if n >= int64(maxCoOwners) {
				return errTooManyOwners()
			}
		}
		res := tx.Model(&Invitation{}).
			Where("tenant_id = ? AND LOWER(email) = LOWER(?) AND status = ? AND store_id IS NULL AND role = ?",
				tenantID, email, StatusAccepted, from).
			Update("role", to)
		if res.Error != nil {
			return fmt.Errorf("invitation: set owner label: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return apperrors.New(http.StatusConflict, "member_changed", "this teammate's role changed; refresh and try again")
		}
		return nil
	})
}
