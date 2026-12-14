package passkey

import (
	"context"
	"errors"
	"log/slog"

	"github.com/mark8ly/marketplace-api/internal/auth/signin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
)

// ResetStore is the part of *Store ResetRemover uses.
type ResetStore interface {
	UserIDForEmailInPool(ctx context.Context, pool, email string) (string, error)
	ListForUser(ctx context.Context, userID string) ([]Credential, error)
	RemoveAllForUser(ctx context.Context, userID string) ([]string, error)
}

// ResetRemover removes a seller's passkeys when their password is reset.
type ResetRemover struct {
	Store    ResetStore
	Sessions interface {
		RevokeByPasskey(ctx context.Context, userID, passkeyID string) (int64, error)
	}
	// Pool is the seller user pool id: a shopper with the same email is never touched.
	Pool    string
	Tenants signin.TenantLister
	Emit    func(audit.Event)
	Logger  *slog.Logger
}

// RemoveAllForEmail revokes the sessions each passkey started, removes the
// passkeys and audits each one. An unknown email removes nothing.
func (r *ResetRemover) RemoveAllForEmail(ctx context.Context, email string) (int, error) {
	uid, err := r.Store.UserIDForEmailInPool(ctx, r.Pool, email)
	if errors.Is(err, ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	creds, err := r.Store.ListForUser(ctx, uid)
	if err != nil || len(creds) == 0 {
		return 0, err
	}
	// Revoke first: once the passkey row is gone its sessions can no longer be found by it.
	for _, c := range creds {
		if _, err := r.Sessions.RevokeByPasskey(ctx, uid, c.ID); err != nil {
			return 0, err
		}
	}
	ids, err := r.Store.RemoveAllForUser(ctx, uid)
	if err != nil {
		return 0, err
	}
	r.audit(ctx, uid, email, ids)
	return len(ids), nil
}

func (r *ResetRemover) audit(ctx context.Context, uid, email string, ids []string) {
	if r.Emit == nil || r.Tenants == nil {
		return
	}
	tenants, err := r.Tenants.ListMemberTenants(ctx, uid)
	if err != nil || len(tenants) == 0 {
		// An audit event needs a tenant; without one there is nowhere to record it.
		if r.Logger != nil {
			r.Logger.Warn("passkey: reset audit skipped", "user_id", uid, "err", err)
		}
		return
	}
	for _, id := range ids {
		r.Emit(audit.Event{
			TenantID: tenants[0], Action: "user.passkey_removed", ResourceType: "passkey", ResourceID: id,
			ActorType: "user", ActorUserID: uid, ActorEmail: email,
			Metadata: map[string]any{"reason": "password_reset"},
		})
	}
}
