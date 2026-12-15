package admin

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// connectStateTTL bounds how long a seller has to approve on Stripe.
const connectStateTTL = 15 * time.Minute

// connectState travels through Stripe's OAuth redirect so the callback knows
// which store started the connection, and can prove it was us.
type connectState struct {
	StoreID  string `json:"s"`
	TenantID string `json:"t"`
	UserID   string `json:"u"`
	// Slug lets the admin callback (on the canonical host) send the seller
	// back to {slug}-admin; it is routing only, and is signed like the rest.
	Slug    string `json:"g"`
	Expires int64  `json:"e"`
}

var errInvalidConnectState = errors.New("stripe connect: invalid or expired state")

// connectStateKey derives the signing key from the session key, so no new
// secret has to be provisioned.
func ConnectStateKey(sessionKey []byte) []byte {
	m := hmac.New(sha256.New, sessionKey)
	m.Write([]byte("stripe-connect-state"))
	return m.Sum(nil)
}

func signConnectState(key []byte, st connectState, now time.Time) string {
	st.Expires = now.Add(connectStateTTL).Unix()
	body, _ := json.Marshal(st)
	payload := base64.RawURLEncoding.EncodeToString(body)
	return payload + "." + base64.RawURLEncoding.EncodeToString(stateMAC(key, payload))
}

func verifyConnectState(key []byte, token string, now time.Time) (connectState, error) {
	payload, sig, ok := strings.Cut(token, ".")
	if !ok || payload == "" || strings.Contains(sig, ".") {
		return connectState{}, errInvalidConnectState
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, stateMAC(key, payload)) {
		return connectState{}, errInvalidConnectState
	}
	body, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return connectState{}, errInvalidConnectState
	}
	var st connectState
	if err := json.Unmarshal(body, &st); err != nil || st.StoreID == "" || now.Unix() > st.Expires {
		return connectState{}, errInvalidConnectState
	}
	return st, nil
}

func stateMAC(key []byte, payload string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(payload))
	return m.Sum(nil)
}
