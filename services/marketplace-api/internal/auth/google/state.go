package google

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// HKDF info strings: one secret (SESSION_ENCRYPT_KEY), a separate key per use.
const (
	stateInfo   = "mark8ly google state v1"
	handoffInfo = "mark8ly google handoff v1"
)

// state is the OAuth state Google carries round trip, sealed so the browser
// can neither read the PKCE verifier nor change where the login lands.
type state struct {
	Kind           string `json:"kind"`
	LinkUID        string `json:"link_uid,omitempty"`
	SessionBinding string `json:"session_binding,omitempty"`
	JTI            string `json:"jti,omitempty"`
	StoreSlug      string `json:"store_slug,omitempty"`
	ReturnTo       string `json:"return_to"`
	Nonce          string `json:"nonce"`
	CodeVerifier   string `json:"code_verifier"`
	// BindingHash ties the state to the browser that started the login (the
	// m8_google_bind cookie): login CSRF needs the victim to carry it.
	BindingHash string `json:"binding_hash"`
	Exp         int64  `json:"exp"`
}

func (s state) expired(now time.Time) bool { return now.Unix() > s.Exp }

// handoff is the shopper's single-use code from the admin callback to the
// store's storefront.
type handoff struct {
	JTI       string `json:"jti"`
	UID       string `json:"uid"`
	Email     string `json:"email"`
	StoreSlug string `json:"store_slug"`
	// BindingHash is the state's: the storefront must present the same
	// m8_google_bind cookie, so the code only works in the starting browser.
	BindingHash string `json:"binding_hash"`
	Exp         int64  `json:"exp"`
}

// sealer is AES-GCM under a key derived from the session secret.
type sealer struct{ aead cipher.AEAD }

func newSealer(secret, info string) (*sealer, error) {
	if secret == "" {
		return nil, errors.New("google: no key")
	}
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, info, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &sealer{aead: aead}, nil
}

func (s *sealer) seal(v any) (string, error) {
	plain, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, nil)), nil
}

func (s *sealer) open(tok string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil {
		return err
	}
	if len(raw) < s.aead.NonceSize() {
		return errors.New("google: sealed value too short")
	}
	n := s.aead.NonceSize()
	plain, err := s.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(plain, v)
}

// randomToken is n random bytes, base64url.
func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand.Read never fails (Go 1.24+)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashBinding(b string) string {
	sum := sha256.Sum256([]byte(b))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
