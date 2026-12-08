package campaign

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/google/uuid"
)

// Campaign unsubscribe links carry the campaign_recipients row id plus an
// HMAC over it, so a link opts out exactly one recipient and can't be guessed
// or forged. Stateless: nothing new is stored per recipient.

// unsubscribePlaceholder stands in for the link while the envelope is rendered
// once per campaign; plain letters, so html/template leaves it untouched.
const unsubscribePlaceholder = "M8UNSUBSCRIBEURLPLACEHOLDER"

var ErrBadUnsubscribeToken = errors.New("campaign: bad unsubscribe token")

const unsubscribeMACLen = 16

// UnsubscribeSigner signs and verifies recipient tokens. The key is derived
// from the API's encryption key with a fixed label, so it is never the
// encryption key itself.
type UnsubscribeSigner struct{ key []byte }

func NewUnsubscribeSigner(secret string) *UnsubscribeSigner {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("mark8ly campaign unsubscribe v1"))
	return &UnsubscribeSigner{key: m.Sum(nil)}
}

func (s *UnsubscribeSigner) mac(id uuid.UUID) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write(id[:])
	return m.Sum(nil)[:unsubscribeMACLen]
}

// Token returns the URL-safe token for one recipient.
func (s *UnsubscribeSigner) Token(recipientID uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString(append(recipientID[:], s.mac(recipientID)...))
}

// Verify returns the recipient id a token was issued for.
func (s *UnsubscribeSigner) Verify(token string) (uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(token))
	if err != nil || len(raw) != 16+unsubscribeMACLen {
		return uuid.Nil, ErrBadUnsubscribeToken
	}
	id, _ := uuid.FromBytes(raw[:16])
	if !hmac.Equal(raw[16:], s.mac(id)) {
		return uuid.Nil, ErrBadUnsubscribeToken
	}
	return id, nil
}

// UnsubscribeURLs are the link shown in the footer and the RFC 8058
// one-click endpoint mail clients POST to.
func UnsubscribeURLs(storefrontBase, token string) (page, oneClick string) {
	base := strings.TrimRight(storefrontBase, "/")
	return base + "/unsubscribe?t=" + token, base + "/api/unsubscribe?t=" + token
}

// UnsubscribeHeaders are the List-Unsubscribe headers Gmail and Yahoo require
// on bulk mail, so their own unsubscribe button works.
func UnsubscribeHeaders(oneClick string) map[string]string {
	return map[string]string{
		"List-Unsubscribe":      "<" + oneClick + ">",
		"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
	}
}
