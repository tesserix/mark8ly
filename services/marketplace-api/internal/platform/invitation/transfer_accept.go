package invitation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
	"github.com/mark8ly/marketplace-api/internal/platform/tenant"
)

// OwnerTransferredOutboxKind is the outbox key for the follow-up work of
// an accepted ownership transfer: role tuples and the billing contact.
const OwnerTransferredOutboxKind = "tenant.owner_transferred"

// BillingEmailUpdater changes a tenant's billing contact on the
// marketplace side. Satisfied by *marketplaceapi.VendorClient.
type BillingEmailUpdater interface {
	UpdateBillingEmail(ctx context.Context, tenantID, email string) error
}

type ownerTransferredPayload struct {
	TenantID   string `json:"tenant_id"`
	FromUserID string `json:"from_user_id"`
	FromEmail  string `json:"from_email"`
	ToUserID   string `json:"to_user_id"`
	ToEmail    string `json:"to_email"`
	// FromStaysOwner: the recipient was a co-owner, so only the primary flag
	// moves and the old primary keeps the owner role (#1565).
	FromStaysOwner bool `json:"from_stays_owner,omitempty"`
}

// TransferView is what the accept page shows before the new owner accepts.
type TransferView struct {
	StoreName string    `json:"store_name"`
	FromEmail string    `json:"from_email"`
	ToEmail   string    `json:"to_email"`
	ExpiresAt time.Time `json:"expires_at"`
}

// pendingByToken resolves a token to this tenant's pending transfer.
func (s *Service) pendingByToken(ctx context.Context, tenantID, token string) (*OwnershipTransfer, error) {
	if err := s.requireTransfers(); err != nil {
		return nil, err
	}
	if token == "" {
		return nil, errNoTransfer()
	}
	tr, err := s.transferRepo.ByTokenHash(ctx, hashToken(token))
	if ae, ok := apperrors.As(err); ok && ae.Status == http.StatusNotFound {
		return nil, errNoTransfer()
	}
	if err != nil {
		return nil, err
	}
	if tr.TenantID != tenantID {
		return nil, errNoTransfer()
	}
	if s.expireIfLapsed(ctx, tr) || tr.Status == TransferExpired {
		return nil, apperrors.New(http.StatusGone, "transfer_expired", "this transfer has expired")
	}
	if tr.Status != TransferPending {
		return nil, errNoTransfer()
	}
	return tr, nil
}

// VerifyTransfer returns what the accept page shows for token.
func (s *Service) VerifyTransfer(ctx context.Context, tenantID, token string) (*TransferView, error) {
	tr, err := s.pendingByToken(ctx, tenantID, token)
	if err != nil {
		return nil, err
	}
	t, err := s.tenantRepo.GetByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return &TransferView{StoreName: t.Name, FromEmail: tr.FromEmail, ToEmail: tr.ToEmail, ExpiresAt: *tr.ExpiresAt}, nil
}

// AcceptTransfer makes actorUID the owner if they are the transfer's
// recipient. The swap commits with an outbox event that moves the role
// tuples and the billing contact; that work also runs once inline.
func (s *Service) AcceptTransfer(ctx context.Context, tenantID, token, actorUID string) error {
	tr, err := s.pendingByToken(ctx, tenantID, token)
	if err != nil {
		return err
	}
	if actorUID == "" || actorUID != tr.ToUserID {
		return apperrors.New(http.StatusForbidden, "transfer_not_for_you", "sign in as "+tr.ToEmail+" to accept this transfer")
	}
	// The recipient must still be an admin or co-owner: the owner may have
	// demoted them in the seven days since the link went out.
	role, rerr := s.fga.GetRole(ctx, actorUID, tenantID)
	if rerr != nil || (role != authz.RoleAdmin && role != authz.RoleOwner) {
		return apperrors.New(http.StatusForbidden, "target_not_admin", "only an admin of this store can become its owner")
	}
	fromRole := "admin"
	if role == authz.RoleOwner {
		fromRole = "owner"
	}
	now := s.now()
	payload := ownerTransferredPayload{
		TenantID: tenantID, FromUserID: tr.FromUserID, FromEmail: tr.FromEmail, ToUserID: tr.ToUserID, ToEmail: tr.ToEmail,
		FromStaysOwner: fromRole == "owner",
	}
	err = s.runInTx(ctx, func(tx *gorm.DB) error {
		if err := s.transferRepo.MarkAccepted(ctx, tx, tr.ID, now); err != nil {
			return err
		}
		if err := s.tenantRepo.SwapOwner(ctx, tx, tenantID, tr.FromUserID, tr.ToUserID, tr.ToEmail); err != nil {
			return err
		}
		if err := s.upsertAdminRow(ctx, tx, tenantID, tr.FromEmail, tr.FromUserID, tr.ToUserID, fromRole); err != nil {
			return err
		}
		if err := s.transferNotice(ctx, tx, tenantID, noticeTransferAccepted); err != nil {
			return err
		}
		return s.transferOutbox(tx, OwnerTransferredOutboxKind, payload, 0)
	})
	if errors.Is(err, tenant.ErrOwnerChanged) {
		tr.Status, tr.DecidedAt, tr.UpdatedAt = TransferCancelled, &now, now
		if serr := s.transferRepo.Save(ctx, nil, tr, TransferPending); serr != nil {
			slog.WarnContext(ctx, "ownership transfer: cancel after owner change failed", "transfer_id", tr.ID, "err", serr)
		}
		s.transferNotice(ctx, nil, tenantID, noticeTransferCancelled)
		s.emitTransfer(tr, "ownership.transfer_cancelled", "", "owner_changed")
		return apperrors.New(http.StatusConflict, "owner_changed", "the store's owner changed since this transfer was sent")
	}
	if err != nil {
		return err
	}

	// Best effort now; the outbox drainer retries until it succeeds.
	if raw, merr := json.Marshal(payload); merr == nil {
		if herr := s.ownerTransferred(ctx, raw); herr != nil {
			slog.WarnContext(ctx, "ownership transfer: inline follow-up failed; outbox will retry", "tenant_id", tenantID, "err", herr)
		}
	}

	tr.Status = TransferAccepted
	storeName := tenantID
	if t, terr := s.tenantRepo.GetByID(ctx, tenantID); terr == nil {
		storeName = t.Name
	}
	vars := notification.OwnershipTransferVars{StoreName: storeName, FromEmail: tr.FromEmail, ToEmail: tr.ToEmail}
	s.sendTransferEmail(ctx, "ownership_transfer_done", tr.FromEmail, tenantID, vars)
	s.sendTransferEmail(ctx, "ownership_transfer_done", tr.ToEmail, tenantID, vars)
	s.emitTransfer(tr, "ownership.transfer_accepted", actorUID, "")
	return nil
}

// NewOwnerTransferredHandler returns the outbox handler that finishes an
// accepted transfer. Every step is idempotent so a redelivery is safe.
// dualKeys mirrors the Zitadel path, where role tuples exist under both
// the user id and the email (see Accept); the GIP path uses the uid only.
// currentOwner reads tenants.owner_user_id: an event whose new owner has
// since handed the store on is stale and is skipped, or a late retry would
// make them owner again.
func NewOwnerTransferredHandler(fga authz.Client, billing BillingEmailUpdater, dualKeys bool, currentOwner func(ctx context.Context, tenantID string) (string, error)) func(ctx context.Context, payload json.RawMessage) error {
	return func(ctx context.Context, raw json.RawMessage) error {
		var p ownerTransferredPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return fmt.Errorf("owner transferred: parse payload: %w", err)
		}
		owner, err := currentOwner(ctx, p.TenantID)
		if err != nil {
			return fmt.Errorf("owner transferred: read owner: %w", err)
		}
		if owner != p.ToUserID {
			slog.WarnContext(ctx, "ownership transfer: stale follow-up skipped", "tenant_id", p.TenantID)
			return nil
		}
		if fga != nil {
			to, from := []string{p.ToUserID}, []string{p.FromUserID}
			if dualKeys {
				to, from = append(to, p.ToEmail), append(from, p.FromEmail)
			}
			// Grant first, then revoke, so the tenant is never ownerless.
			for _, k := range to {
				if err := fga.WriteOwnership(ctx, k, p.TenantID); err != nil {
					return fmt.Errorf("owner transferred: grant owner: %w", err)
				}
			}
			// A co-owner recipient leaves the old primary a co-owner.
			for _, k := range from {
				if p.FromStaysOwner {
					break
				}
				if err := fga.WriteRole(ctx, k, authz.RoleAdmin, p.TenantID); err != nil {
					return fmt.Errorf("owner transferred: grant admin: %w", err)
				}
			}
			// The old owner may hold owner under either key whatever the path.
			for _, k := range []string{p.FromUserID, p.FromEmail} {
				if p.FromStaysOwner {
					break
				}
				if err := fga.DeleteTuple(ctx, k, string(authz.RoleOwner), p.TenantID); err != nil {
					return fmt.Errorf("owner transferred: revoke owner: %w", err)
				}
			}
			for _, k := range to {
				if err := fga.DeleteTuple(ctx, k, string(authz.RoleAdmin), p.TenantID); err != nil {
					return fmt.Errorf("owner transferred: revoke admin: %w", err)
				}
			}
		}
		if billing != nil {
			if err := billing.UpdateBillingEmail(ctx, p.TenantID, p.ToEmail); err != nil {
				return fmt.Errorf("owner transferred: billing email: %w", err)
			}
		}
		return nil
	}
}
