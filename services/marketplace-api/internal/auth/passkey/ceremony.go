package passkey

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

var (
	ErrOriginNotAllowed   = errors.New("passkey: origin not allowed")
	ErrVerificationFailed = errors.New("passkey: verification failed")
	ErrSignCountRegressed = errors.New("passkey: sign count regressed")
)

// User is the account a passkey is registered to; its WebAuthn user handle is []byte(ID).
type User struct{ ID, Email, DisplayName string }

func (u User) WebAuthnID() []byte   { return []byte(u.ID) }
func (u User) WebAuthnName() string { return u.Email }
func (u User) WebAuthnDisplayName() string {
	if u.DisplayName == "" {
		return u.Email
	}
	return u.DisplayName
}
func (u User) WebAuthnCredentials() []webauthn.Credential { return nil }

// owner is the user a discoverable login resolved to, holding the one credential presented.
type owner struct {
	User
	cred webauthn.Credential
}

func (o owner) WebAuthnCredentials() []webauthn.Credential { return []webauthn.Credential{o.cred} }

// Ceremonies runs WebAuthn registration and discoverable sign-in. Each
// ceremony is bound to the single origin it began at.
type Ceremonies struct {
	store   *Store
	rpID    string
	android []string
	now     func() time.Time
}

func NewCeremonies(store *Store, rpID string, android []string) *Ceremonies {
	return &Ceremonies{store: store, rpID: rpID, android: android, now: time.Now}
}

func (c *Ceremonies) relyingParty(origin string) (*webauthn.WebAuthn, error) {
	if !AllowedOrigin(c.rpID, origin, c.android) {
		return nil, ErrOriginNotAllowed
	}
	origins := []string{origin}
	if strings.HasPrefix(origin, androidOriginPrefix) {
		// The app is signed with any configured key (Play's app-signing key,
		// the upload key), so an Android ceremony accepts each of them.
		origins = androidOrigins(c.android)
	}
	// An opaque android: origin in RPOrigins is matched by exact string comparison.
	return webauthn.New(&webauthn.Config{RPID: c.rpID, RPDisplayName: "Mark8ly", RPOrigins: origins})
}

func (c *Ceremonies) put(ctx context.Context, kind, userID, origin string, sess *webauthn.SessionData, options any) (string, json.RawMessage, error) {
	data, err := json.Marshal(sess)
	if err != nil {
		return "", nil, err
	}
	out, err := json.Marshal(options)
	if err != nil {
		return "", nil, err
	}
	id, err := c.store.PutChallenge(ctx, Challenge{Kind: kind, UserID: userID, Origin: origin, SessionData: data, ExpiresAt: c.now().Add(ChallengeTTL)})
	if err != nil {
		return "", nil, err
	}
	return id, out, nil
}

// take consumes the challenge and rebuilds the relying party from the origin stored with it.
func (c *Ceremonies) take(ctx context.Context, id, kind string) (Challenge, *webauthn.WebAuthn, webauthn.SessionData, error) {
	var sess webauthn.SessionData
	ch, err := c.store.TakeChallenge(ctx, id, kind, c.now())
	if err != nil {
		return ch, nil, sess, err
	}
	rp, err := c.relyingParty(ch.Origin)
	if err != nil {
		return ch, nil, sess, err
	}
	if err := json.Unmarshal(ch.SessionData, &sess); err != nil {
		return ch, nil, sess, err
	}
	return ch, rp, sess, nil
}

func verifyErr(err error) error { return fmt.Errorf("%w: %v", ErrVerificationFailed, err) }

// BeginLogin starts a discoverable sign-in that requires user verification.
func (c *Ceremonies) BeginLogin(ctx context.Context, origin string) (string, json.RawMessage, error) {
	rp, err := c.relyingParty(origin)
	if err != nil {
		return "", nil, err
	}
	opts, sess, err := rp.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return "", nil, err
	}
	return c.put(ctx, KindLogin, "", origin, sess, opts)
}

// FinishLogin verifies the assertion and returns the matched credential after recording its use.
func (c *Ceremonies) FinishLogin(ctx context.Context, challengeID string, credential json.RawMessage) (Credential, error) {
	_, rp, sess, err := c.take(ctx, challengeID, KindLogin)
	if err != nil {
		return Credential{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return Credential{}, verifyErr(err)
	}
	var stored Credential
	var lookupErr error
	handler := func(rawID, _ []byte) (webauthn.User, error) {
		stored, lookupErr = c.store.ByCredentialID(ctx, rawID)
		if lookupErr != nil {
			return nil, lookupErr
		}
		return owner{User{ID: stored.UserID}, webauthn.Credential{
			ID: stored.CredentialID, PublicKey: stored.PublicKey,
			Authenticator: webauthn.Authenticator{AAGUID: stored.AAGUID, SignCount: stored.SignCount},
			// The library refuses an assertion whose backup-eligible flag differs from this.
			Flags: webauthn.CredentialFlags{BackupEligible: stored.BackupEligible, BackupState: stored.BackupState},
		}}, nil
	}
	// The library checks challenge, origin, rpIdHash, UP and UV flags, backup
	// eligibility, the user handle against the stored owner, and the signature.
	if _, _, err := rp.ValidatePasskeyLogin(handler, sess, parsed); err != nil {
		if lookupErr != nil {
			return Credential{}, lookupErr
		}
		return Credential{}, verifyErr(err)
	}
	n := parsed.Response.AuthenticatorData.Counter
	bs := parsed.Response.AuthenticatorData.Flags.HasBackupState()
	if stored.SignCount != 0 && n <= stored.SignCount {
		return Credential{}, ErrSignCountRegressed
	}
	now := c.now()
	if err := c.store.Touch(ctx, stored.ID, n, bs, now); err != nil {
		return Credential{}, err
	}
	stored.SignCount, stored.BackupState, stored.LastUsedAt = n, bs, &now
	return stored, nil
}

// BeginRegister starts registering a discoverable, user-verified passkey for u,
// excluding the authenticators that already hold one of existing.
func (c *Ceremonies) BeginRegister(ctx context.Context, origin string, u User, existing []Credential) (string, json.RawMessage, error) {
	rp, err := c.relyingParty(origin)
	if err != nil {
		return "", nil, err
	}
	exclude := make([]protocol.CredentialDescriptor, len(existing))
	for i, e := range existing {
		tr := make([]protocol.AuthenticatorTransport, len(e.Transports))
		for j, t := range e.Transports {
			tr[j] = protocol.AuthenticatorTransport(t)
		}
		exclude[i] = protocol.CredentialDescriptor{Type: protocol.PublicKeyCredentialType, CredentialID: e.CredentialID, Transport: tr}
	}
	opts, sess, err := rp.BeginRegistration(u,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		}),
		webauthn.WithExclusions(exclude))
	if err != nil {
		return "", nil, err
	}
	return c.put(ctx, KindRegister, u.ID, origin, sess, opts)
}

// FinishRegister verifies the attestation and stores the new passkey for userID.
func (c *Ceremonies) FinishRegister(ctx context.Context, challengeID, userID string, credential json.RawMessage, name string) (Credential, error) {
	_, rp, sess, err := c.take(ctx, challengeID, KindRegister)
	if err != nil {
		return Credential{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		return Credential{}, verifyErr(err)
	}
	// Refuses a challenge begun for another user: the session holds its user handle.
	wc, err := rp.CreateCredential(User{ID: userID}, sess, parsed)
	if err != nil {
		return Credential{}, verifyErr(err)
	}
	if name = strings.TrimSpace(name); name == "" {
		name = authenticatorName(wc.Authenticator.AAGUID)
	}
	tr := make([]string, len(wc.Transport))
	for i, t := range wc.Transport {
		tr[i] = string(t)
	}
	cred := Credential{
		UserID: userID, Name: name, CredentialID: wc.ID, PublicKey: wc.PublicKey,
		AAGUID: wc.Authenticator.AAGUID, SignCount: wc.Authenticator.SignCount, Transports: tr,
		BackupEligible: wc.Flags.BackupEligible, BackupState: wc.Flags.BackupState,
	}
	if cred.ID, err = c.store.Add(ctx, cred); err != nil {
		return Credential{}, err
	}
	return cred, nil
}

// Names of common passkey providers by AAGUID (community
// passkey-authenticator-aaguids list). Only well-established entries: an
// unknown AAGUID falls back to "Passkey", a wrong one would mislabel a key.
var aaguidNames = map[string]string{
	"fbfc3007-154e-4ecc-8c0b-6e020557d7bd": "iCloud Keychain",
	"ea9b8d66-4d01-1d21-3ce4-b6b48cb575d4": "Google Password Manager",
	"adce0002-35bc-c60a-648b-0b25f1f05503": "Chrome on Mac",
	"08987058-cadc-4b81-b6e1-30de50dcbe96": "Windows Hello",
	"bada5566-a7aa-401f-bd96-45619a55120d": "1Password",
	"d548826e-79b4-db40-a3d8-11116f7e8349": "Bitwarden",
}

func authenticatorName(aaguid []byte) string {
	if id, err := uuid.FromBytes(aaguid); err == nil {
		if n, ok := aaguidNames[id.String()]; ok {
			return n
		}
	}
	return "Passkey"
}
