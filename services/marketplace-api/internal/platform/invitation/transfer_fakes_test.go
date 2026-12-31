package invitation

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/platform/audit"
	"github.com/mark8ly/marketplace-api/internal/platform/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
	"github.com/mark8ly/marketplace-api/internal/platform/tenant"
)

// --- doubles for the ownership-transfer tests --------------------------

type memTransferRepo struct {
	mu   sync.Mutex
	rows map[string]*OwnershipTransfer
	seq  int
	// afterRead, when set, runs once right after Active returns a row, to
	// stand in for another request changing it before this one writes.
	afterRead func(row *OwnershipTransfer)
}

func (m *memTransferRepo) fireAfterRead(id string) {
	m.mu.Lock()
	hook := m.afterRead
	m.afterRead = nil
	if hook != nil {
		hook(m.rows[id])
	}
	m.mu.Unlock()
}

func newMemTransferRepo() *memTransferRepo {
	return &memTransferRepo{rows: map[string]*OwnershipTransfer{}}
}

func (m *memTransferRepo) Create(_ context.Context, t *OwnershipTransfer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.TenantID == t.TenantID && (r.Status == TransferAwaitingCode || r.Status == TransferPending) {
			return apperrors.Conflict("transfer_active", "an ownership transfer is already in progress")
		}
	}
	m.seq++
	t.ID = "tr-" + string(rune('0'+m.seq))
	cp := *t
	m.rows[t.ID] = &cp
	return nil
}

func (m *memTransferRepo) Active(_ context.Context, tenantID string) (*OwnershipTransfer, error) {
	m.mu.Lock()
	var found *OwnershipTransfer
	for _, r := range m.rows {
		if r.TenantID == tenantID && (r.Status == TransferAwaitingCode || r.Status == TransferPending) {
			cp := *r
			found = &cp
		}
	}
	m.mu.Unlock()
	if found != nil {
		m.fireAfterRead(found.ID)
	}
	return found, nil
}

func (m *memTransferRepo) ByTokenHash(_ context.Context, hash string) (*OwnershipTransfer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.TokenHash != nil && *r.TokenHash == hash {
			cp := *r
			return &cp, nil
		}
	}
	return nil, apperrors.NotFound("transfer_not_found", "no ownership transfer matches this link")
}

func (m *memTransferRepo) BumpAttempts(_ context.Context, id string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[id]
	if r == nil || r.Status != TransferAwaitingCode {
		return 0, errNoTransfer()
	}
	r.CodeAttempts++
	return r.CodeAttempts, nil
}

func (m *memTransferRepo) Save(_ context.Context, _ *gorm.DB, t *OwnershipTransfer, from string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.rows[t.ID]; r == nil || r.Status != from {
		return errNoTransfer()
	}
	cp := *t
	m.rows[t.ID] = &cp
	return nil
}

func (m *memTransferRepo) get(id string) *OwnershipTransfer {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *m.rows[id]
	return &cp
}

type transferTenantRepo struct {
	tenant.Repository
	t          tenant.Tenant
	otherOwner map[string]bool // emails that own some other tenant
	swapErr    error
	swapped    []string
}

func (r *transferTenantRepo) GetByID(_ context.Context, id string) (*tenant.Tenant, error) {
	if id != r.t.ID {
		return nil, apperrors.NotFound("tenant_not_found", "no tenant")
	}
	cp := r.t
	return &cp, nil
}

func (r *transferTenantRepo) OwnerEmailExists(_ context.Context, email string) (bool, error) {
	return r.otherOwner[strings.ToLower(email)] || strings.EqualFold(email, r.t.OwnerEmail), nil
}

func (r *transferTenantRepo) SwapOwner(_ context.Context, _ *gorm.DB, tenantID, from, to, toEmail string) error {
	if r.swapErr != nil {
		return r.swapErr
	}
	if tenantID != r.t.ID || from != r.t.OwnerUserID {
		return tenant.ErrOwnerChanged
	}
	r.t.OwnerUserID, r.t.OwnerEmail = to, toEmail
	r.swapped = append(r.swapped, to)
	return nil
}

type transferInviteRepo struct {
	Repository
	members map[string]*Invitation // by lower email
	labels  map[string]string
	removed map[string]bool
}

func (r *transferInviteRepo) MarkRemovedByEmail(_ context.Context, tenantID, email string) error {
	k := strings.ToLower(email)
	if inv, ok := r.members[k]; !ok || inv.TenantID != tenantID {
		return nil
	}
	if r.removed == nil {
		r.removed = map[string]bool{}
	}
	r.removed[k] = true
	delete(r.members, k)
	return nil
}

func (r *transferInviteRepo) FindAcceptedByEmail(_ context.Context, tenantID, email string) (*Invitation, error) {
	inv, ok := r.members[strings.ToLower(email)]
	if !ok || inv.TenantID != tenantID {
		return nil, apperrors.NotFound("member_not_found", "no such member")
	}
	return inv, nil
}

func (r *transferInviteRepo) UpdateRoleByEmail(_ context.Context, _, email, role string) error {
	if _, ok := r.members[strings.ToLower(email)]; !ok {
		return apperrors.NotFound("member_not_found", "no such member")
	}
	if r.labels == nil {
		r.labels = map[string]string{}
	}
	r.labels[strings.ToLower(email)] = role
	return nil
}

type captureSender struct {
	mu   sync.Mutex
	sent []notification.Email
}

func (c *captureSender) Send(_ context.Context, msg notification.Email) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, msg)
	return nil
}

func (c *captureSender) to(addr string) []notification.Email {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []notification.Email
	for _, m := range c.sent {
		if strings.EqualFold(m.To, addr) {
			out = append(out, m)
		}
	}
	return out
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)
var tokenInURL = regexp.MustCompile(`token=([A-Za-z0-9_\-]+)`)

func lastCodeTo(t *testing.T, s *captureSender, addr string) string {
	t.Helper()
	msgs := s.to(addr)
	if len(msgs) == 0 {
		t.Fatalf("no email to %s", addr)
	}
	code := sixDigits.FindString(msgs[len(msgs)-1].TextBody)
	if code == "" {
		t.Fatalf("no 6-digit code in email to %s", addr)
	}
	return code
}

func member(tenantID, email, role, uid string) *Invitation {
	u := uid
	return &Invitation{ID: "inv-" + email, TenantID: tenantID, Email: email, Role: role, Status: StatusAccepted, AcceptedByUserID: &u}
}

type transferFixture struct {
	svc     *Service
	fga     *authz.FakeClient
	repo    *memTransferRepo
	tenants *transferTenantRepo
	invites *transferInviteRepo
	sender  *captureSender
	events  []string
	notices []string // titles posted to the admin bell
	now     time.Time
}

func newTransferFixture(t *testing.T) *transferFixture {
	t.Helper()
	ctx := context.Background()
	f := &transferFixture{
		fga:  authz.NewFake(),
		repo: newMemTransferRepo(),
		tenants: &transferTenantRepo{
			t:          tenant.Tenant{ID: "tid-1", Name: "Bondi", OwnerUserID: "uid-owner", OwnerEmail: "owner@example.com"},
			otherOwner: map[string]bool{},
		},
		invites: &transferInviteRepo{members: map[string]*Invitation{
			"admin@example.com": member("tid-1", "admin@example.com", "admin", "uid-admin"),
			"staff@example.com": member("tid-1", "staff@example.com", "staff", "uid-staff"),
		}},
		sender: &captureSender{},
		now:    time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC),
	}
	for uid, role := range map[string]authz.Role{"uid-owner": authz.RoleOwner, "uid-admin": authz.RoleAdmin, "uid-staff": authz.RoleStaff} {
		if err := f.fga.WriteRole(ctx, uid, role, "tid-1"); err != nil {
			t.Fatal(err)
		}
	}
	f.svc = NewService(Config{
		Repo: f.invites, TenantRepo: f.tenants, FGA: f.fga, Sender: f.sender,
		EmailFrom: "noreply@example.com", SupportEmail: "help@example.com",
		TransferRepo:      f.repo,
		TransferAcceptURL: func(slug, token string) string { return "https://admin.example.com/accept-transfer?token=" + token },
	})
	f.svc.now = func() time.Time { return f.now }
	f.svc.auditEmit = func(ev audit.Event) { f.events = append(f.events, ev.Action) }
	f.svc.teamNotice = func(_ context.Context, _ *gorm.DB, tenantID string, n teamNotice) error {
		f.notices = append(f.notices, n.title)
		return nil
	}
	return f
}

func (f *transferFixture) hasEvent(action string) bool {
	for _, e := range f.events {
		if e == action {
			return true
		}
	}
	return false
}

func appCode(err error) string {
	if ae, ok := apperrors.As(err); ok {
		return ae.Code
	}
	return ""
}

func (m *memTransferRepo) MarkAccepted(_ context.Context, _ *gorm.DB, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok || r.Status != TransferPending {
		return apperrors.New(410, "no_transfer", "there is no ownership transfer in progress")
	}
	r.Status, r.DecidedAt = TransferAccepted, &at
	return nil
}
