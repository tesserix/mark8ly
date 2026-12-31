package invitation

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mark8ly/marketplace-api/internal/platform/audit"
	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
)

// RemoveMemberInput identifies who to remove and who is asking.
type RemoveMemberInput struct {
	TenantID    string
	TargetEmail string
	ActorUID    string
}

// removableRoles are every tenant role a member can hold. A role change
// leaves the old tuple in place, so removal clears all of them. Owner is
// included for a co-owner grant that lands after the label was read; the
// main owner is refused before this runs (#1565).
var removableRoles = []authz.Role{authz.RoleOwner, authz.RoleAdmin, authz.RoleStaff, authz.RoleViewer, authz.RoleCashier}

// RemoveMember takes a teammate off the tenant: their roles go, their
// member row is revoked, and they are emailed. The owner can remove anyone
// but themselves; an admin can remove staff, viewers and cashiers. A
// transfer in flight to the removed member is cancelled.
func (s *Service) RemoveMember(ctx context.Context, in RemoveMemberInput) error {
	tenantID := strings.TrimSpace(in.TenantID)
	email := strings.ToLower(strings.TrimSpace(in.TargetEmail))
	actorUID := strings.TrimSpace(in.ActorUID)
	if tenantID == "" || email == "" || actorUID == "" {
		return apperrors.BadRequest("invalid_input", "tenant_id, email and uid are required")
	}

	actorRole, err := s.actorRole(ctx, actorUID, tenantID)
	if err != nil {
		return err
	}
	if actorRole != authz.RoleOwner && actorRole != authz.RoleAdmin {
		return apperrors.New(http.StatusForbidden, "forbidden", "you do not have permission to remove teammates")
	}
	t, err := s.tenantRepo.GetByID(ctx, tenantID)
	if err != nil {
		return err
	}
	if strings.EqualFold(email, t.OwnerEmail) {
		return apperrors.New(http.StatusForbidden, "forbidden", "the owner can't be removed — transfer ownership first")
	}
	inv, err := s.repo.FindAcceptedByEmail(ctx, tenantID, email)
	if err != nil {
		return err
	}
	targetUID := ""
	if inv.AcceptedByUserID != nil {
		targetUID = *inv.AcceptedByUserID
	}
	if targetUID == actorUID {
		return apperrors.New(http.StatusForbidden, "forbidden", "you can't remove yourself")
	}
	role := strings.ToLower(inv.Role)
	// Removal clears removableRoles only; a co-owner's owner grant goes
	// through the co-owner flow first (#1565).
	if role == "owner" {
		return apperrors.New(http.StatusForbidden, "target_is_coowner", "remove them as a co-owner first")
	}
	if actorRole == authz.RoleAdmin && role == "admin" {
		return apperrors.New(http.StatusForbidden, "forbidden", "only the owner can remove an admin")
	}

	s.cancelTransferTo(ctx, tenantID, email, actorUID)

	// Revoke access before hiding the row, so a failure leaves them listed
	// and the remove can be retried. Both identity keys, as Accept writes both.
	if s.fga != nil {
		keys := []string{email}
		if targetUID != "" {
			keys = append(keys, targetUID)
		}
		for _, k := range keys {
			for _, r := range removableRoles {
				if err := s.fga.DeleteTuple(ctx, k, string(r), tenantID); err != nil {
					return apperrors.Wrap(err, http.StatusInternalServerError, "authz_write_failed", "failed to remove access")
				}
			}
			if inv.StoreID != nil {
				if err := s.fga.DeleteRoleObject(ctx, k, inv.Role, "store", *inv.StoreID); err != nil {
					return apperrors.Wrap(err, http.StatusInternalServerError, "authz_write_failed", "failed to remove access")
				}
			}
		}
	}
	if err := s.repo.MarkRemovedByEmail(ctx, tenantID, email); err != nil {
		return err
	}

	storeID := ""
	if inv.StoreID != nil {
		storeID = *inv.StoreID
	}
	s.auditEmit(audit.Event{
		TenantID: tenantID, StoreID: storeID, Action: "staff.removed",
		ResourceType: "staff_member", ResourceID: targetUID, Severity: "warning",
		ActorType: "user", ActorUserID: actorUID,
		Metadata: map[string]any{"target_email": email, "previous_role": role},
	})
	s.sendRemovedEmail(ctx, email, tenantID, t.Name)
	return nil
}

// cancelTransferTo cancels the tenant's transfer in flight if it is to email.
// Best effort: the accept path re-checks that the recipient is still an admin.
func (s *Service) cancelTransferTo(ctx context.Context, tenantID, email, actorUID string) {
	if s.transferRepo == nil {
		return
	}
	tr, err := s.transferRepo.Active(ctx, tenantID)
	if err != nil || tr == nil || !strings.EqualFold(tr.ToEmail, email) {
		return
	}
	from := tr.Status
	now := s.now()
	tr.Status, tr.DecidedAt, tr.UpdatedAt = TransferCancelled, &now, now
	if err := s.transferRepo.Save(ctx, nil, tr, from); err != nil {
		slog.WarnContext(ctx, "remove member: cancel transfer failed", "transfer_id", tr.ID, "err", err)
		return
	}
	if from == TransferPending {
		s.transferNotice(ctx, nil, tr.TenantID, noticeTransferCancelled)
	}
	s.emitTransfer(tr, "ownership.transfer_cancelled", actorUID, "recipient_removed")
}

func (s *Service) sendRemovedEmail(ctx context.Context, to, tenantID, storeName string) {
	if s.sender == nil {
		return
	}
	vars := notification.TeamMemberRemovedVars{StoreName: storeName, SupportEmail: s.supportEmail}
	var (
		msg notification.Email
		err error
	)
	if s.loader != nil {
		msg, err = s.loader.Render(ctx, "team_member_removed", to, s.emailFrom, tenantID, vars)
	} else {
		msg, err = notification.RenderEmbedded("team_member_removed", to, s.emailFrom, tenantID, vars)
	}
	if err == nil {
		err = s.sender.Send(ctx, msg)
	}
	if err != nil {
		slog.WarnContext(ctx, "remove member: email failed", "tenant_id", tenantID, "err", err)
	}
}
