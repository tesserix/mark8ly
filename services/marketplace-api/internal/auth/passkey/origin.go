package passkey

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strings"
)

var slugRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

// AllowedOrigin reports whether a ceremony may run at origin: the admin's
// canonical host, a store's slug admin host, the bare RP ID (iOS native), or
// the Android app signed with one of androidCertSHA256 (hex, colons allowed).
// Matching is exact; browsers send origins lowercase and without a default port.
func AllowedOrigin(rpID, origin string, androidCertSHA256 []string) bool {
	if rpID == "" {
		return false
	}
	if origin == "https://"+rpID || origin == "https://admin."+rpID {
		return true
	}
	if host, ok := strings.CutPrefix(origin, "https://"); ok {
		if slug, ok := strings.CutSuffix(host, "-admin."+rpID); ok && slugRe.MatchString(slug) {
			return true
		}
	}
	for _, fp := range androidCertSHA256 {
		b, err := hex.DecodeString(strings.ReplaceAll(fp, ":", ""))
		if err == nil && len(b) == sha256.Size && origin == "android:apk-key-hash:"+base64.RawURLEncoding.EncodeToString(b) {
			return true
		}
	}
	return false
}
