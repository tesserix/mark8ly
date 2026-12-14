//go:build integration

package passkey_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"

	"github.com/mark8ly/marketplace-api/internal/auth/passkey"
)

const (
	rpID   = "mark8ly.com"
	origin = "https://admin.mark8ly.com"

	flagUP = 0x01
	flagUV = 0x04
	flagBE = 0x08
	flagBS = 0x10
	flagAT = 0x40
)

// iCloud Keychain's AAGUID, so registration should name the passkey after it.
var icloudAAGUID = []byte{0xfb, 0xfc, 0x30, 0x07, 0x15, 0x4e, 0x4e, 0xcc, 0x8c, 0x0b, 0x6e, 0x02, 0x05, 0x57, 0xd7, 0xbd}

var b64 = base64.RawURLEncoding

// fakeAuthenticator plays a platform authenticator: one ES256 key, one credential.
type fakeAuthenticator struct {
	key    *ecdsa.PrivateKey
	credID []byte
	count  uint32
}

func newAuthenticator(t *testing.T) *fakeAuthenticator {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 16)
	rand.Read(id)
	return &fakeAuthenticator{key: k, credID: id}
}

func (a *fakeAuthenticator) authData(t *testing.T, flags byte) []byte {
	h := sha256.Sum256([]byte(rpID))
	b := append(h[:], flags)
	b = binary.BigEndian.AppendUint32(b, a.count)
	if flags&flagAT != 0 {
		b = append(b, icloudAAGUID...)
		b = binary.BigEndian.AppendUint16(b, uint16(len(a.credID)))
		b = append(b, a.credID...)
		pub, err := a.key.PublicKey.ECDH()
		if err != nil {
			t.Fatal(err)
		}
		raw := pub.Bytes() // 0x04 || X || Y
		cose, err := webauthncbor.Marshal(webauthncose.EC2PublicKeyData{
			PublicKeyData: webauthncose.PublicKeyData{KeyType: int64(webauthncose.EllipticKey), Algorithm: int64(webauthncose.AlgES256)},
			Curve:         int64(webauthncose.P256), XCoord: raw[1:33], YCoord: raw[33:],
		})
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, cose...)
	}
	return b
}

func clientData(typ string, options json.RawMessage, origin string) []byte {
	var o struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	_ = json.Unmarshal(options, &o)
	cd, _ := json.Marshal(map[string]any{"type": typ, "challenge": o.PublicKey.Challenge, "origin": origin})
	return cd
}

func (a *fakeAuthenticator) create(t *testing.T, options json.RawMessage, origin string, flags byte) json.RawMessage {
	att, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": a.authData(t, flags|flagAT)})
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(map[string]any{
		"id": b64.EncodeToString(a.credID), "rawId": b64.EncodeToString(a.credID), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(clientData("webauthn.create", options, origin)),
			"attestationObject": b64.EncodeToString(att),
		},
	})
	return out
}

func (a *fakeAuthenticator) get(t *testing.T, options json.RawMessage, origin string, flags byte, userID string) json.RawMessage {
	ad := a.authData(t, flags)
	cd := clientData("webauthn.get", options, origin)
	h := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, ad...), h[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(map[string]any{
		"id": b64.EncodeToString(a.credID), "rawId": b64.EncodeToString(a.credID), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(cd),
			"authenticatorData": b64.EncodeToString(ad),
			"signature":         b64.EncodeToString(sig),
			"userHandle":        b64.EncodeToString([]byte(userID)),
		},
	})
	return out
}

func register(t *testing.T, c *passkey.Ceremonies, a *fakeAuthenticator, userID string) passkey.Credential {
	t.Helper()
	return registerWith(t, c, a, userID, flagUP|flagUV)
}

func registerWith(t *testing.T, c *passkey.Ceremonies, a *fakeAuthenticator, userID string, flags byte) passkey.Credential {
	t.Helper()
	ctx := context.Background()
	id, opts, err := c.BeginRegister(ctx, origin, passkey.User{ID: userID, Email: userID + "@example.com", DisplayName: "Test"}, nil)
	if err != nil {
		t.Fatalf("BeginRegister: %v", err)
	}
	cred, err := c.FinishRegister(ctx, id, userID, a.create(t, opts, origin, flags), "")
	if err != nil {
		t.Fatalf("FinishRegister: %v", err)
	}
	return cred
}

func login(t *testing.T, c *passkey.Ceremonies, a *fakeAuthenticator, userID, at string, flags byte) (passkey.Credential, error) {
	t.Helper()
	ctx := context.Background()
	id, opts, err := c.BeginLogin(ctx, origin)
	if err != nil {
		t.Fatalf("BeginLogin: %v", err)
	}
	return c.FinishLogin(ctx, id, a.get(t, opts, at, flags, userID))
}

func TestRegisterThenLogin(t *testing.T) {
	c := passkey.NewCeremonies(newStore(t), rpID, nil)
	a := newAuthenticator(t)
	reg := register(t, c, a, "u-1")
	if reg.ID == "" || reg.UserID != "u-1" || string(reg.CredentialID) != string(a.credID) {
		t.Fatalf("registered %+v", reg)
	}
	if reg.Name != "iCloud Keychain" {
		t.Errorf("name = %q, want iCloud Keychain", reg.Name)
	}

	a.count = 1
	got, err := login(t, c, a, "u-1", origin, flagUP|flagUV)
	if err != nil {
		t.Fatalf("FinishLogin: %v", err)
	}
	if got.ID != reg.ID || got.UserID != "u-1" || got.SignCount != 1 || got.LastUsedAt == nil {
		t.Fatalf("login returned %+v, want credential %s with count 1", got, reg.ID)
	}
}

func TestLoginRequiresUserVerification(t *testing.T) {
	c := passkey.NewCeremonies(newStore(t), rpID, nil)
	a := newAuthenticator(t)
	register(t, c, a, "u-1")
	a.count = 1
	if _, err := login(t, c, a, "u-1", origin, flagUP); !errors.Is(err, passkey.ErrVerificationFailed) {
		t.Fatalf("err = %v, want ErrVerificationFailed", err)
	}
}

func TestRegisterRequiresUserVerification(t *testing.T) {
	ctx := context.Background()
	c := passkey.NewCeremonies(newStore(t), rpID, nil)
	a := newAuthenticator(t)
	id, opts, err := c.BeginRegister(ctx, origin, passkey.User{ID: "u-1", Email: "u@example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.FinishRegister(ctx, id, "u-1", a.create(t, opts, origin, flagUP), ""); !errors.Is(err, passkey.ErrVerificationFailed) {
		t.Fatalf("err = %v, want ErrVerificationFailed", err)
	}
}

func TestFinishWithDifferentOriginRefused(t *testing.T) {
	c := passkey.NewCeremonies(newStore(t), rpID, nil)
	a := newAuthenticator(t)
	register(t, c, a, "u-1")
	a.count = 1
	// Another allowed origin, but not the one the ceremony began at.
	if _, err := login(t, c, a, "u-1", "https://shop-admin.mark8ly.com", flagUP|flagUV); !errors.Is(err, passkey.ErrVerificationFailed) {
		t.Fatalf("err = %v, want ErrVerificationFailed", err)
	}
}

func TestRegisterForOtherUserRefused(t *testing.T) {
	ctx := context.Background()
	c := passkey.NewCeremonies(newStore(t), rpID, nil)
	a := newAuthenticator(t)
	id, opts, err := c.BeginRegister(ctx, origin, passkey.User{ID: "u-1", Email: "u@example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.FinishRegister(ctx, id, "u-2", a.create(t, opts, origin, flagUP|flagUV), ""); !errors.Is(err, passkey.ErrVerificationFailed) {
		t.Fatalf("err = %v, want ErrVerificationFailed", err)
	}
}

func TestChallengeSingleUse(t *testing.T) {
	ctx := context.Background()
	c := passkey.NewCeremonies(newStore(t), rpID, nil)
	a := newAuthenticator(t)
	register(t, c, a, "u-1")
	a.count = 1
	id, opts, err := c.BeginLogin(ctx, origin)
	if err != nil {
		t.Fatal(err)
	}
	resp := a.get(t, opts, origin, flagUP|flagUV, "u-1")
	if _, err := c.FinishLogin(ctx, id, resp); err != nil {
		t.Fatal(err)
	}
	if _, err := c.FinishLogin(ctx, id, resp); !errors.Is(err, passkey.ErrNotFound) {
		t.Fatalf("replay err = %v, want ErrNotFound", err)
	}
}

func TestSignCountRegressionRefused(t *testing.T) {
	c := passkey.NewCeremonies(newStore(t), rpID, nil)

	a := newAuthenticator(t)
	a.count = 5
	register(t, c, a, "u-1")
	a.count = 3
	if _, err := login(t, c, a, "u-1", origin, flagUP|flagUV); !errors.Is(err, passkey.ErrSignCountRegressed) {
		t.Fatalf("stored 5, presented 3: err = %v, want ErrSignCountRegressed", err)
	}

	// Authenticators without a counter (most synced passkeys) always send 0.
	z := newAuthenticator(t)
	register(t, c, z, "u-2")
	if _, err := login(t, c, z, "u-2", origin, flagUP|flagUV); err != nil {
		t.Fatalf("stored 0, presented 0: %v", err)
	}
}

func TestLoginFromAndroidApp(t *testing.T) {
	ctx := context.Background()
	const fp = "FA:C6:17:45:DC:09:03:78:6F:B9:ED:E6:2A:96:2B:39:9F:73:48:F0:BB:6F:89:9B:83:32:66:75:91:03:3B:9C"
	const app = "android:apk-key-hash:-sYXRdwJA3hvue3mKpYrOZ9zSPC7b4mbgzJmdZEDO5w"
	c := passkey.NewCeremonies(newStore(t), rpID, []string{fp})
	a := newAuthenticator(t)
	reg := register(t, c, a, "u-1")
	id, opts, err := c.BeginLogin(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.FinishLogin(ctx, id, a.get(t, opts, app, flagUP|flagUV, "u-1"))
	if err != nil || got.ID != reg.ID {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestBackupEligibilityEnforced(t *testing.T) {
	c := passkey.NewCeremonies(newStore(t), rpID, nil)
	a := newAuthenticator(t)
	reg := registerWith(t, c, a, "u-1", flagUP|flagUV|flagBE)
	if !reg.BackupEligible || reg.BackupState {
		t.Fatalf("registered flags BE=%v BS=%v, want BE only", reg.BackupEligible, reg.BackupState)
	}
	// Backup state may change between uses; it is recorded.
	got, err := login(t, c, a, "u-1", origin, flagUP|flagUV|flagBE|flagBS)
	if err != nil {
		t.Fatalf("BE=1 sign-in: %v", err)
	}
	if !got.BackupState {
		t.Error("backup state not updated on sign-in")
	}
	// Eligibility may not change.
	_, err = login(t, c, a, "u-1", origin, flagUP|flagUV)
	if !errors.Is(err, passkey.ErrVerificationFailed) || !strings.Contains(err.Error(), "Backup Eligible") {
		t.Fatalf("BE=0 for a BE=1 credential: err = %v, want ErrVerificationFailed on backup eligibility", err)
	}
}

func TestFinishWithMalformedChallengeID(t *testing.T) {
	c := passkey.NewCeremonies(newStore(t), rpID, nil)
	if _, err := c.FinishLogin(context.Background(), "not-a-uuid", json.RawMessage(`{}`)); !errors.Is(err, passkey.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestRegisterSameCredentialTwice(t *testing.T) {
	c := passkey.NewCeremonies(newStore(t), rpID, nil)
	a := newAuthenticator(t)
	register(t, c, a, "u-1")
	ctx := context.Background()
	id, opts, err := c.BeginRegister(ctx, origin, passkey.User{ID: "u-1", Email: "u@example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.FinishRegister(ctx, id, "u-1", a.create(t, opts, origin, flagUP|flagUV), ""); !errors.Is(err, passkey.ErrAlreadyRegistered) {
		t.Fatalf("err = %v, want ErrAlreadyRegistered", err)
	}
}

// An Android ceremony accepts every configured signing key: Play-installed
// builds carry Google's app-signing key, sideloaded ones the upload key.
func TestAndroidCeremonyAcceptsEveryConfiguredKey(t *testing.T) {
	ctx := context.Background()
	fpA := "FA:C6:17:45:DC:09:03:78:6F:B9:ED:E6:2A:96:2B:39:9F:73:48:F0:BB:6F:89:9B:83:32:66:75:91:03:3B:9C"
	fpB := strings.Repeat("0B:", 31) + "0B"
	fpC := strings.Repeat("0C:", 31) + "0C"
	originOf := func(fp string) string {
		var b []byte
		for _, h := range strings.Split(fp, ":") {
			var v byte
			for _, ch := range h {
				v = v<<4 | byte(strings.IndexRune("0123456789ABCDEF", ch))
			}
			b = append(b, v)
		}
		return "android:apk-key-hash:" + b64.EncodeToString(b)
	}
	first, ok := passkey.NativeOrigin(rpID, "android", []string{fpA, fpB})
	if !ok || first != originOf(fpA) {
		t.Fatalf("NativeOrigin = %q, %v", first, ok)
	}
	c := passkey.NewCeremonies(newStore(t), rpID, []string{fpA, fpB})
	a := newAuthenticator(t)

	// Registration begun at the stored (first) origin, completed by the B-signed build.
	id, opts, err := c.BeginRegister(ctx, first, passkey.User{ID: "u-1", Email: "u@example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := c.FinishRegister(ctx, id, "u-1", a.create(t, opts, originOf(fpB), flagUP|flagUV), "")
	if err != nil {
		t.Fatalf("register as B: %v", err)
	}

	id, opts, err = c.BeginLogin(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.FinishLogin(ctx, id, a.get(t, opts, originOf(fpB), flagUP|flagUV, "u-1"))
	if err != nil || got.ID != reg.ID {
		t.Fatalf("login as B: %+v, %v", got, err)
	}

	id, opts, err = c.BeginLogin(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.FinishLogin(ctx, id, a.get(t, opts, originOf(fpC), flagUP|flagUV, "u-1")); !errors.Is(err, passkey.ErrVerificationFailed) {
		t.Fatalf("unconfigured key C: %v", err)
	}
	// A web ceremony still binds its single origin, never the Android keys.
	id, opts, err = c.BeginLogin(ctx, origin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.FinishLogin(ctx, id, a.get(t, opts, originOf(fpB), flagUP|flagUV, "u-1")); !errors.Is(err, passkey.ErrVerificationFailed) {
		t.Fatalf("web ceremony took an Android origin: %v", err)
	}
}
