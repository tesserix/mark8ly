package invitation

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/mark8ly/marketplace-api/internal/platform/audit"
	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
	"github.com/mark8ly/marketplace-api/internal/platform/tenant"
)

// Ownership transfer (#1699): the owner picks an accepted admin, confirms
// with a code emailed to the owner, and the admin accepts from an emailed
// link. Nothing about the tenant changes until accept.
const (
	transferCodeTTL     = 10 * time.Minute
	transferMaxAttempts = 5
	transferAcceptTTL   = 7 * 24 * time.Hour
)

func errNotOwner() error {
	return apperrors.New(http.StatusForbidden, "not_owner", "only the store owner can do this")
}

func errNoTransfer() error {
	return apperrors.New(http.StatusGone, "no_transfer", "there is no ownership transfer in progress")
}

func (s *Service) requireTransfers() error {
	if s.transferRepo == nil {
		return apperrors.New(http.StatusServiceUnavailable, "transfers_unavailable", "ownership transfer is not available")
	}
	return nil
}

// requireOwner returns the tenant when actorUID is its owner.
func (s *Service) requireOwner(ctx context.Context, tenantID, actorUID string) (*tenant.Tenant, error) {
	role, err := s.actorRole(ctx, actorUID, tenantID)
	if ae, ok := apperrors.As(err); ok && ae.Status == http.StatusForbidden {
		return nil, errNotOwner()
	}
	if err != nil {
		return nil, err
	}
	if role != authz.RoleOwner {
		return nil, errNotOwner()
	}
	return s.tenantRepo.GetByID(ctx, tenantID)
}

// requirePrimary is requireOwner for the main owner only: a transfer moves
// billing, which co-owners don't hold (#1565).
func (s *Service) requirePrimary(ctx context.Context, tenantID, actorUID string) (*tenant.Tenant, error) {
	t, err := s.requireOwner(ctx, tenantID, actorUID)
	if err != nil {
		return nil, err
	}
	if t.OwnerUserID != actorUID {
		return nil, apperrors.New(http.StatusForbidden, "not_primary_owner", "only the main owner can transfer ownership")
	}
	return t, nil
}

// StartTransfer begins handing tenantID to the admin with toEmail and
// emails the owner a code to confirm it.
func (s *Service) StartTransfer(ctx context.Context, tenantID, actorUID, toEmail string) (*OwnershipTransfer, error) {
	if err := s.requireTransfers(); err != nil {
		return nil, err
	}
	tenantID = strings.TrimSpace(tenantID)
	toEmail = strings.ToLower(strings.TrimSpace(toEmail))
	if tenantID == "" || actorUID == "" || !strings.Contains(toEmail, "@") {
		return nil, apperrors.BadRequest("invalid_input", "tenant id, uid and a valid email are required")
	}
	t, err := s.requirePrimary(ctx, tenantID, actorUID)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(toEmail, t.OwnerEmail) {
		return nil, apperrors.New(http.StatusUnprocessableEntity, "target_is_self", "you already own this store")
	}

	notAdmin := apperrors.New(http.StatusUnprocessableEntity, "target_not_admin",
		"you can only transfer the store to an admin who has accepted their invitation")
	inv, err := s.repo.FindAcceptedByEmail(ctx, tenantID, toEmail)
	if err != nil {
		if ae, ok := apperrors.As(err); ok && ae.Status == http.StatusNotFound {
			return nil, notAdmin
		}
		return nil, err
	}
	// An admin or a co-owner (#1565) can become the primary owner.
	if inv.StoreID != nil || (!strings.EqualFold(inv.Role, string(authz.RoleAdmin)) && !strings.EqualFold(inv.Role, string(authz.RoleOwner))) ||
		inv.AcceptedByUserID == nil || *inv.AcceptedByUserID == "" {
		return nil, notAdmin
	}
	// The invitation label can lag the role grant; trust the grant.
	if role, err := s.fga.GetRole(ctx, *inv.AcceptedByUserID, tenantID); err != nil || (role != authz.RoleAdmin && role != authz.RoleOwner) {
		return nil, notAdmin
	}
	if *inv.AcceptedByUserID == actorUID {
		return nil, apperrors.New(http.StatusUnprocessableEntity, "target_is_self", "you already own this store")
	}
	// One email owns at most one tenant (tenants_owner_email_unique).
	owns, err := s.tenantRepo.OwnerEmailExists(ctx, toEmail)
	if err != nil {
		return nil, err
	}
	if owns {
		return nil, apperrors.New(http.StatusUnprocessableEntity, "target_owns_another_store",
			"this admin already owns another store with the same email, so they can't own this one too")
	}

	code, codeHash, err := newTransferCode()
	if err != nil {
		return nil, apperrors.Wrap(err, 500, "code_generation_failed", "could not create a confirmation code")
	}
	now := s.now()
	tr := &OwnershipTransfer{
		TenantID: tenantID, FromUserID: t.OwnerUserID, FromEmail: strings.ToLower(t.OwnerEmail),
		ToUserID: *inv.AcceptedByUserID, ToEmail: toEmail, Status: TransferAwaitingCode,
		CodeHash: codeHash, CodeExpiresAt: now.Add(transferCodeTTL), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.transferRepo.Create(ctx, tr); err != nil {
		return nil, err
	}
	s.sendTransferEmail(ctx, "ownership_transfer_code", tr.FromEmail, tenantID, notification.OwnershipTransferVars{
		StoreName: t.Name, ToEmail: toEmail, Code: code,
	})
	s.emitTransfer(tr, "ownership.transfer_requested", actorUID, "")
	return tr, nil
}

// ConfirmTransfer checks the owner's code and, if it matches, emails the
// new owner an accept link valid for seven days.
func (s *Service) ConfirmTransfer(ctx context.Context, tenantID, actorUID, code string) (*OwnershipTransfer, error) {
	if err := s.requireTransfers(); err != nil {
		return nil, err
	}
	t, err := s.requirePrimary(ctx, tenantID, actorUID)
	if err != nil {
		return nil, err
	}
	tr, err := s.activeTransfer(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if tr == nil || tr.Status != TransferAwaitingCode {
		return nil, errNoTransfer()
	}
	now := s.now()
	if now.After(tr.CodeExpiresAt) {
		return nil, apperrors.New(http.StatusUnprocessableEntity, "code_expired", "this code has expired; cancel and start again")
	}
	// Count the attempt in the row before comparing, so concurrent guesses
	// cannot each read the same count and slip past the cap.
	attempts, err := s.transferRepo.BumpAttempts(ctx, tr.ID)
	if err != nil {
		return nil, err
	}
	tr.CodeAttempts = attempts
	tooMany := func() error {
		tr.Status, tr.DecidedAt, tr.UpdatedAt = TransferCancelled, &now, now
		if err := s.transferRepo.Save(ctx, nil, tr, TransferAwaitingCode); err != nil && appErrCode(err) != "no_transfer" {
			return err
		}
		s.emitTransfer(tr, "ownership.transfer_cancelled", actorUID, "too_many_attempts")
		return apperrors.New(http.StatusTooManyRequests, "too_many_attempts", "too many wrong codes; the transfer was cancelled")
	}
	if attempts > transferMaxAttempts {
		return nil, tooMany()
	}
	if bcrypt.CompareHashAndPassword([]byte(tr.CodeHash), []byte(strings.TrimSpace(code))) != nil {
		if attempts >= transferMaxAttempts {
			return nil, tooMany()
		}
		return nil, apperrors.New(http.StatusUnprocessableEntity, "code_invalid", "that code is not right")
	}

	token, hash, err := newToken()
	if err != nil {
		return nil, apperrors.Wrap(err, 500, "token_generation_failed", "could not create the accept link")
	}
	expires := now.Add(transferAcceptTTL)
	tr.Status, tr.TokenHash, tr.ExpiresAt, tr.UpdatedAt = TransferPending, &hash, &expires, now
	if err := s.transferRepo.Save(ctx, nil, tr, TransferAwaitingCode); err != nil {
		return nil, err
	}
	url := ""
	if s.transferAcceptURL != nil {
		url = s.transferAcceptURL(s.defaultStoreSlug(ctx, tenantID), token)
	}
	s.sendTransferEmail(ctx, "ownership_transfer_invite", tr.ToEmail, tenantID, notification.OwnershipTransferVars{
		StoreName: t.Name, FromEmail: tr.FromEmail, AcceptURL: url, ExpiresOn: expires.Format("2 January 2006"),
	})
	s.emitTransfer(tr, "ownership.transfer_confirmed", actorUID, "")
	return tr, nil
}

// CancelTransfer stops the tenant's in-flight transfer.
func (s *Service) CancelTransfer(ctx context.Context, tenantID, actorUID string) error {
	if err := s.requireTransfers(); err != nil {
		return err
	}
	t, err := s.requirePrimary(ctx, tenantID, actorUID)
	if err != nil {
		return err
	}
	tr, err := s.activeTransfer(ctx, tenantID)
	if err != nil {
		return err
	}
	if tr == nil {
		return errNoTransfer()
	}
	from := tr.Status
	wasPending := from == TransferPending
	now := s.now()
	tr.Status, tr.DecidedAt, tr.UpdatedAt = TransferCancelled, &now, now
	if err := s.transferRepo.Save(ctx, nil, tr, from); err != nil {
		return err
	}
	if wasPending {
		s.sendTransferEmail(ctx, "ownership_transfer_cancelled", tr.ToEmail, tenantID, notification.OwnershipTransferVars{
			StoreName: t.Name, ToEmail: tr.ToEmail,
		})
		s.transferNotice(ctx, nil, tenantID, noticeTransferCancelled)
	}
	s.emitTransfer(tr, "ownership.transfer_cancelled", actorUID, "owner_cancelled")
	return nil
}

// GetTransfer returns the tenant's in-flight transfer, or nil.
func (s *Service) GetTransfer(ctx context.Context, tenantID string) (*OwnershipTransfer, error) {
	if err := s.requireTransfers(); err != nil {
		return nil, err
	}
	return s.activeTransfer(ctx, tenantID)
}

// activeTransfer loads the in-flight transfer, expiring it first if its
// accept link has lapsed.
func (s *Service) activeTransfer(ctx context.Context, tenantID string) (*OwnershipTransfer, error) {
	tr, err := s.transferRepo.Active(ctx, tenantID)
	if err != nil || tr == nil {
		return nil, err
	}
	if s.expireIfLapsed(ctx, tr) {
		return nil, nil
	}
	return tr, nil
}

// expireIfLapsed marks a pending transfer past its accept date as expired.
func (s *Service) expireIfLapsed(ctx context.Context, tr *OwnershipTransfer) bool {
	now := s.now()
	if tr.Status != TransferPending || tr.ExpiresAt == nil || !now.After(*tr.ExpiresAt) {
		return false
	}
	tr.Status, tr.DecidedAt, tr.UpdatedAt = TransferExpired, &now, now
	if err := s.transferRepo.Save(ctx, nil, tr, TransferPending); err != nil {
		slog.WarnContext(ctx, "ownership transfer: save expiry failed", "transfer_id", tr.ID, "err", err)
		return true
	}
	s.transferNotice(ctx, nil, tr.TenantID, noticeTransferExpired)
	s.emitTransfer(tr, "ownership.transfer_expired", "", "")
	return true
}

func (s *Service) sendTransferEmail(ctx context.Context, key, to, tenantID string, vars notification.OwnershipTransferVars) {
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
		slog.WarnContext(ctx, "ownership transfer: email failed", "template", key, "tenant_id", tenantID, "err", err)
	}
}

func (s *Service) emitTransfer(tr *OwnershipTransfer, action, actorUID, reason string) {
	actorType := "user"
	if actorUID == "" {
		actorType = "system"
	}
	meta := map[string]any{"from_email": tr.FromEmail, "to_email": tr.ToEmail}
	if reason != "" {
		meta["reason"] = reason
	}
	s.auditEmit(audit.Event{
		TenantID: tr.TenantID, Action: action, ResourceType: "ownership_transfer", ResourceID: tr.ID,
		Severity: "warning", ActorType: actorType, ActorUserID: actorUID, Metadata: meta,
	})
}

// newTransferCode returns a 6-digit code and its bcrypt hash.
func newTransferCode() (string, string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return "", "", err
	}
	return code, string(hash), nil
}

// appErrCode returns err's apperrors code, or "".
func appErrCode(err error) string {
	if ae, ok := apperrors.As(err); ok {
		return ae.Code
	}
	return ""
}
