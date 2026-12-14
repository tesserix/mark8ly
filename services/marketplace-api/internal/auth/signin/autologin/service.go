// Package autologin runs everything that stands between a verified identity
// and a minted session cookie: OpenFGA tenant membership (with retry), the
// MFA gate, new-device evaluation, the email-OTP step-up, session minting,
// the session registry row and the audit event.
//
// It is deliberately provider-agnostic. The identity provider (Cognito, via
// internal/auth/signin's POST /auth/login) authenticates the user by its own
// means and then calls CompleteForProvider, so the post-identity gauntlet has
// exactly one implementation.
//
// The membership check retries because the outbox drainer ships the role
// a moment after the onboarding completion DB tx commits. Without retry, a
// login straight after onboarding races the drainer and loses ~10% of the
// time, surfacing as "tenant not found".
package autologin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/deviceguard"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usersessions"
)

// MembershipChecker is the one authorization question login asks. The
// configured authz client (OpenFGA or Postgres roles) satisfies it.
type MembershipChecker interface {
	CheckMembership(ctx context.Context, userID, tenantID string) (bool, error)
}

// MFAStatusChecker is the narrow interface autologin needs from the
// MFA service: "is this user enrolled and enabled?" Kept as an
// interface so the autologin package doesn't take a hard dependency
// on the usermfa types.
type MFAStatusChecker interface {
	IsEnabled(ctx context.Context, userID string) (bool, error)
}

// DeviceEvaluator reports whether a login came from a device the
// account has not used before, alerting the user when it has not.
type DeviceEvaluator interface {
	Evaluate(ctx context.Context, l deviceguard.Login) (bool, error)
}

// ChallengeIssuer mails a one-time sign-in code to the address.
type ChallengeIssuer interface {
	IssueChallenge(ctx context.Context, email, ip string) error
}

// SessionRegistry records the session a sign-in starts. *usersessions.Repository.
type SessionRegistry interface {
	Create(ctx context.Context, p usersessions.CreateParams) (string, error)
}

// Service is the autologin business logic.
type Service struct {
	fga      MembershipChecker
	sessions *session.Manager
	registry SessionRegistry
	mfa      MFAStatusChecker
	devices  DeviceEvaluator
	emailOTP ChallengeIssuer
	// demoEmails is a set, lower-cased at construction so the hot path
	// does no allocation and no per-entry comparison.
	demoEmails map[string]struct{}
	audit      *audit.Client // optional — nil/no-op when marketplace-api is not wired
	logger     *slog.Logger
	policy     RetryPolicy
}

// RetryPolicy controls the FGA-check retry loop. Defaults are conservative.
type RetryPolicy struct {
	// MaxAttempts is the total number of CheckMembership calls (including
	// the first). 0 → 8 (default).
	MaxAttempts int
	// InitialBackoff is the wait before the second attempt. 0 → 50ms.
	InitialBackoff time.Duration
	// MaxBackoff caps the per-attempt wait. 0 → 500ms.
	MaxBackoff time.Duration
}

// Config holds Service dependencies.
type Config struct {
	FGA      MembershipChecker
	Sessions *session.Manager
	// Registry is the side-table of active sessions. Optional — when
	// nil, the login path still mints JWT cookies normally and the
	// admin "Active sessions" UI just stays empty.
	Registry SessionRegistry
	// MFA is the TOTP enrolment checker. Optional — when nil, every
	// login skips the challenge step (pre-MFA behaviour). When wired,
	// a login short-circuits to MintPending + MFARequired whenever
	// the user has a verified enrolment on file.
	MFA MFAStatusChecker
	// Devices raises new-device security alerts. Optional — when nil,
	// logins are not checked against device history.
	Devices DeviceEvaluator
	// EmailOTP gates unrecognised devices behind a mailed code. Optional
	// — when nil, a new device is alerted about but not challenged,
	// which is the pre-feature behaviour.
	EmailOTP ChallengeIssuer
	// Audit posts cross-service audit events to marketplace-api. Optional.
	Audit  *audit.Client
	Logger *slog.Logger
	Policy RetryPolicy
	// DemoEmails are accounts that skip the new-device email-OTP step-up.
	// See config.DemoLoginEmails for why this is an allowlist of
	// identities and not a fixed code. Empty changes nothing.
	DemoEmails []string
}

// NewService constructs a Service. Defaults are applied to Policy.
func NewService(cfg Config) *Service {
	p := cfg.Policy
	if p.MaxAttempts == 0 {
		p.MaxAttempts = 8
	}
	if p.InitialBackoff == 0 {
		p.InitialBackoff = 50 * time.Millisecond
	}
	if p.MaxBackoff == 0 {
		p.MaxBackoff = 500 * time.Millisecond
	}
	return &Service{
		fga:        cfg.FGA,
		sessions:   cfg.Sessions,
		registry:   cfg.Registry,
		mfa:        cfg.MFA,
		devices:    cfg.Devices,
		emailOTP:   cfg.EmailOTP,
		demoEmails: normaliseDemoEmails(cfg.DemoEmails),
		audit:      cfg.Audit,
		logger:     cfg.Logger,
		policy:     p,
	}
}

// Request carries the login's workspace and client metadata into the shared
// gauntlet.
type Request struct {
	WorkspaceTenant string // The Mark8ly tenant UUID the user is logging into
	// Client metadata captured for the sessions UI. Best-effort — when
	// any field is empty, the row shows a sensible placeholder ("Browser").
	Device    string
	IPAddress string
	UserAgent string
	// Country is an ISO-3166 alpha-2 code resolved at the edge, or "".
	Country string
}

// Result is what a completed login returns on success.
type Result struct {
	UID      string
	Email    string
	TenantID string
	// MFARequired is true when the user has MFA enabled and the session
	// cookie was NOT minted. Instead a short-lived pending cookie was
	// written; the caller must complete POST /auth/mfa-challenge before
	// any authenticated request will succeed.
	MFARequired bool
	// EmailOTPRequired is true when the login came from an unrecognised
	// device and a code was mailed instead of a session being minted.
	// The caller must complete POST /auth/otp/verify.
	EmailOTPRequired bool
	// RegistrySessionID is the user_sessions row written for this login,
	// or "" when no row was written (a step-up is outstanding, no registry
	// is wired, or the write failed). Mobile tokens are bound to it.
	RegistrySessionID string
}

// Errors. Each maps to a specific HTTP response in the handler.
var (
	ErrNotMember       = errors.New("autologin: user is not a member of the tenant")
	ErrFGAUnreachable  = errors.New("autologin: openfga is unreachable")
	ErrSessionMintFail = errors.New("autologin: failed to mint session")
	// ErrSessionRecordFail: a passkey sign-in's registry row could not be
	// written. Fatal for passkeys only: without the row, removing the
	// passkey could never end the session.
	ErrSessionRecordFail = errors.New("autologin: failed to record passkey session")
	// ErrChallengeSendFail means the device was unrecognised but the code
	// could not be delivered. Deliberately fatal to the login: falling
	// through to a session would let anyone who can disrupt the mail path
	// walk straight past the new-device gate.
	ErrChallengeSendFail = errors.New("autologin: failed to send sign-in code")
)

// ProviderPasskey is the LoginContext.Provider of a passkey sign-in.
const ProviderPasskey = "passkey"

// Identity is the outcome of authenticating a user, independent of which
// provider did it. Everything downstream of this type — membership, MFA,
// device and OTP gating, session minting — is provider-agnostic.
type Identity struct {
	UID      string
	Email    string
	TenantID string
	// Provider labels the audit event's "method" field with who actually
	// authenticated this login. CompleteForProvider always sets it; the
	// empty case only falls back to a default label so an audit event can
	// never be written with no method at all.
	Provider string
	// PasskeyID is the passkey used, recorded on the registry row; empty otherwise.
	PasskeyID string
}

// auditMethod returns the audit event's "method" label for id, defaulting to
// "auto_login" — the label this service has always written — when a caller
// leaves Provider unset.
func auditMethod(id Identity) string {
	if id.Provider == "" {
		return "auto_login"
	}
	return id.Provider
}

// LoginContext is a verified identity plus the client metadata of the
// request it arrived on.
type LoginContext struct {
	UID       string
	Email     string
	TenantID  string
	UserAgent string
	IPAddress string
	Device    string
	Country   string
	// Provider labels the audit event; empty is "cognito" (the password login).
	Provider string
	// PasskeyID is the passkey used when Provider is "passkey".
	PasskeyID string
}

// CompleteForProvider is the exported entry point for an identity provider
// that has already verified the user (POST /auth/login after Cognito accepts
// the password) and just needs the shared gauntlet: membership, the MFA gate,
// deviceguard, the email-OTP step-up, session minting.
//
// It maps LoginContext onto Request field-for-field so UserAgent, IPAddress,
// Device and Country reach completeLogin intact. Passing these empty is not
// an option: deviceguard fingerprints the user agent, and Fingerprint("") is
// a constant every user would share — silently collapsing new-device
// detection for every login.
func (s *Service) CompleteForProvider(ctx context.Context, w http.ResponseWriter, lc LoginContext) (*Result, error) {
	provider := lc.Provider
	if provider == "" {
		provider = "cognito"
	}
	return s.completeLogin(ctx, w, Identity{
		UID:       lc.UID,
		Email:     lc.Email,
		TenantID:  lc.TenantID,
		Provider:  provider,
		PasskeyID: lc.PasskeyID,
	}, Request{
		WorkspaceTenant: lc.TenantID,
		Device:          lc.Device,
		IPAddress:       lc.IPAddress,
		UserAgent:       lc.UserAgent,
		Country:         lc.Country,
	})
}

// completeLogin runs every gate that stands between a verified identity and a
// minted session: FGA membership (with the outbox-race retry), the MFA gate,
// new-device evaluation, the email-OTP step-up, then the session cookie,
// registry row and audit event.
//
// It is deliberately provider-agnostic: any provider that has satisfied its
// own credential and factor checks arrives here with an Identity and is
// subject to exactly the same gates, so providers cannot drift apart in what
// they enforce after login.
func (s *Service) completeLogin(ctx context.Context, w http.ResponseWriter, id Identity, req Request) (*Result, error) {
	// Step 2: check FGA membership with retry. THE BUG-FIX LOOP.
	if err := s.checkMembershipWithRetry(ctx, id.UID, req.WorkspaceTenant); err != nil {
		return nil, err
	}

	// Step 2b: gate on MFA enrolment. Users with a verified TOTP
	// enrolment must complete a second factor before they see a real
	// session cookie. We write a short-lived pending cookie carrying
	// just enough context to finish the challenge without re-verifying
	// the credential, and flag MFARequired on the result so the handler
	// can respond with the right HTTP shape.
	// A passkey is already two factors (possession + user verification), so it
	// skips TOTP and the email code; the device check below still runs so the
	// new-device alert goes out.
	skipStepUp := id.Provider == ProviderPasskey && id.PasskeyID != ""

	if s.mfa != nil && !skipStepUp {
		enabled, err := s.mfa.IsEnabled(ctx, id.UID)
		if err != nil && s.logger != nil {
			s.logger.Warn("autologin: mfa status check failed — treating as disabled",
				"err", err, "user_id", id.UID)
		}
		if enabled {
			if err := s.sessions.MintPending(w, session.Pending{
				Kind:     session.PendingKindTOTP,
				UID:      id.UID,
				Email:    id.Email,
				TenantID: req.WorkspaceTenant,
			}); err != nil {
				return nil, fmt.Errorf("%w: %w", ErrSessionMintFail, err)
			}
			return &Result{
				UID:         id.UID,
				Email:       id.Email,
				TenantID:    req.WorkspaceTenant,
				MFARequired: true,
			}, nil
		}
	}

	device := req.Device
	if device == "" {
		device = "Browser"
	}
	fingerprint := deviceguard.Fingerprint(req.UserAgent)

	// Step 2c: device history. Evaluated BEFORE the session row is
	// written, otherwise the row we are about to insert would itself
	// make this device look familiar and every alert would be
	// suppressed. Evaluate also dispatches the new-device alert, which
	// is why it runs even when the login is about to be challenged —
	// the attempt is what the account holder needs to hear about.
	newDevice := false
	switch {
	case s.IsDemoAccount(id.Email):
		// A demo account is shared by design: every prospect arrives on an
		// unrecognised device, so the step-up mails a code to an inbox they
		// cannot read and the alert mails the owner about a stranger who is
		// the intended audience. Both are noise here, and Evaluate is what
		// produces both — so it is skipped outright rather than called and
		// its verdict discarded.
		//
		// Nothing is lost by not calling it. Evaluate only READS history;
		// the row that records this device is the session registry row
		// written further down, which still happens.
		//
		// Logged loudly because an account weaker than the rest of the
		// platform should be visible in the logs, not only in config.
		if s.logger != nil {
			s.logger.Warn("autologin: demo account — new-device check and email OTP skipped",
				"user_id", id.UID,
				"tenant_id", req.WorkspaceTenant,
				"ip", req.IPAddress)
		}
	case s.devices != nil:
		isNew, err := s.devices.Evaluate(ctx, deviceguard.Login{
			UserID:      id.UID,
			Email:       id.Email,
			Fingerprint: fingerprint,
			Device:      device,
			IPAddress:   req.IPAddress,
			Country:     req.Country,
			At:          time.Now().UTC(),
		})
		if err != nil && s.logger != nil {
			s.logger.Warn("deviceguard: evaluate failed", "err", err, "user_id", id.UID)
		}
		newDevice = isNew
	}

	// Step 2d: an unrecognised device must prove control of the account's
	// email before it gets a session. This is what makes signing in on a
	// second device safe rather than merely possible.
	if newDevice && s.emailOTP != nil && !skipStepUp {
		if err := s.emailOTP.IssueChallenge(ctx, id.Email, req.IPAddress); err != nil {
			if s.logger != nil {
				s.logger.Error("autologin: challenge send failed",
					"err", err, "user_id", id.UID, "tenant_id", req.WorkspaceTenant)
			}
			return nil, fmt.Errorf("%w: %w", ErrChallengeSendFail, err)
		}
		if err := s.sessions.MintPending(w, session.Pending{
			Kind:        session.PendingKindEmailOTP,
			UID:         id.UID,
			Email:       id.Email,
			TenantID:    req.WorkspaceTenant,
			Fingerprint: fingerprint,
			Device:      device,
			IPAddress:   req.IPAddress,
		}); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrSessionMintFail, err)
		}
		return &Result{
			UID:              id.UID,
			Email:            id.Email,
			TenantID:         req.WorkspaceTenant,
			EmailOTPRequired: true,
		}, nil
	}

	// Step 3 (best-effort): record the new session in the registry for
	// the admin "Active sessions" UI. Written before the cookie so the
	// cookie can carry the row id, which is what lets revoking the row end
	// this web session. A DB failure here must not break login — the
	// cookie is then minted without an id, as cookies were before — except
	// for a passkey sign-in, which removing the passkey must be able to end.
	var registryID string
	if s.registry != nil {
		rowID, err := s.registry.Create(ctx, usersessions.CreateParams{
			UserID:      id.UID,
			TenantID:    req.WorkspaceTenant,
			Device:      device,
			IPAddress:   req.IPAddress,
			UserAgent:   req.UserAgent,
			Fingerprint: fingerprint,
			PasskeyID:   id.PasskeyID,
		})
		if err != nil && id.PasskeyID != "" {
			return nil, fmt.Errorf("%w: %w", ErrSessionRecordFail, err)
		}
		if err != nil && s.logger != nil {
			s.logger.Warn("usersessions: create failed", "err", err, "user_id", id.UID)
		}
		registryID = rowID
	}

	// Step 4: mint the session cookie.
	if err := s.sessions.Mint(w, session.Session{
		UID:       id.UID,
		Email:     id.Email,
		TenantID:  req.WorkspaceTenant,
		SessionID: registryID,
	}); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSessionMintFail, err)
	}

	// Step 5 (best-effort): emit cross-service audit event. Async, never
	// blocks login — a slow or down marketplace-api must not delay the
	// happy path.
	s.audit.EmitAsync(audit.Event{
		TenantID:     req.WorkspaceTenant,
		Action:       "user.signed_in",
		ResourceType: "user",
		ResourceID:   id.UID,
		ActorType:    "user",
		ActorUserID:  id.UID,
		ActorEmail:   id.Email,
		IPAddress:    req.IPAddress,
		UserAgent:    req.UserAgent,
		Metadata:     map[string]any{"device": req.Device, "method": auditMethod(id)},
	})

	return &Result{
		UID:               id.UID,
		Email:             id.Email,
		TenantID:          req.WorkspaceTenant,
		RegistrySessionID: registryID,
	}, nil
}

// checkMembershipWithRetry is the auth-bug #2 fix on the auth-bff side.
//
// The outbox drainer in platform-api ships the FGA tuple a moment after the
// onboarding completion DB tx commits. There's a tiny window (typically
// 0-200ms) between commit and tuple visibility. Without retry, the login
// races the drainer and loses ~10% of the time, causing "tenant not found"
// right after onboarding.
//
// With retry: the call waits up to MaxAttempts × backoff for the tuple to
// appear. Total budget is ~2 seconds in the default policy. If the tuple
// is still missing after that, we return ErrNotMember (the drainer is
// genuinely failing — admin should investigate).
func (s *Service) checkMembershipWithRetry(ctx context.Context, userID, tenantID string) error {
	// An unwired client is an outage, not a crash — report it as such
	// rather than dereferencing nil into a recovered panic and a 500.
	if s.fga == nil {
		return fmt.Errorf("%w: authz client not configured", ErrFGAUnreachable)
	}

	backoff := s.policy.InitialBackoff
	var lastErr error

	for attempt := 1; attempt <= s.policy.MaxAttempts; attempt++ {
		ok, err := s.fga.CheckMembership(ctx, userID, tenantID)
		if err != nil {
			lastErr = err
			// Network/FGA error: retry with backoff (transient).
		} else if ok {
			// Membership tuple is visible — we're done.
			return nil
		}
		// Either ok=false (tuple not yet visible) or err != nil (transient).
		// Either way: back off and try again.

		if attempt == s.policy.MaxAttempts {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > s.policy.MaxBackoff {
			backoff = s.policy.MaxBackoff
		}
	}

	if lastErr != nil {
		return fmt.Errorf("%w: %s", ErrFGAUnreachable, lastErr)
	}
	return ErrNotMember
}

// normaliseDemoEmails lower-cases and trims the configured addresses into a
// set, dropping blanks. Done once at construction rather than per login.
func normaliseDemoEmails(emails []string) map[string]struct{} {
	if len(emails) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		normalised := strings.ToLower(strings.TrimSpace(email))
		if normalised != "" {
			set[normalised] = struct{}{}
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}

// IsDemoAccount reports whether this address is one of the configured demo
// accounts. Exact match on the whole address, case-insensitive.
//
// No wildcard, prefix or domain matching, deliberately: the blast radius of
// this function is every merchant's new-device protection, and a rule that
// can match more than it was written for is how that gets widened by
// accident.
func (s *Service) IsDemoAccount(email string) bool {
	if len(s.demoEmails) == 0 {
		return false
	}
	_, ok := s.demoEmails[strings.ToLower(strings.TrimSpace(email))]
	return ok
}
