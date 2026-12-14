package passkey

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strings"
)

var slugRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

// AllowedWebOrigin reports whether origin is an admin page: the canonical
// admin host or a store's slug admin host. The web routes accept only these;
// the native apps' origins (https://<rpID>, android:) come only through the
// mobile routes, which derive them from the platform.
func AllowedWebOrigin(rpID, origin string) bool {
	if rpID == "" {
		return false
	}
	if origin == "https://admin."+rpID {
		return true
	}
	host, ok := strings.CutPrefix(origin, "https://")
	if !ok {
		return false
	}
	slug, ok := strings.CutSuffix(host, "-admin."+rpID)
	return ok && slugRe.MatchString(slug)
}

// AllowedOrigin reports whether a ceremony may run at origin: the admin's
// canonical host, a store's slug admin host, the bare RP ID (iOS native), or
// the Android app signed with one of androidCertSHA256 (hex, colons allowed).
// Matching is exact; browsers send origins lowercase and without a default port.
func AllowedOrigin(rpID, origin string, androidCertSHA256 []string) bool {
	if rpID == "" {
		return false
	}
	if origin == "https://"+rpID || AllowedWebOrigin(rpID, origin) {
		return true
	}
	for _, fp := range androidCertSHA256 {
		if o, ok := androidOrigin(fp); ok && origin == o {
			return true
		}
	}
	return false
}

// androidOrigin is the origin an Android app signed with the certificate
// whose SHA-256 fingerprint is fp (hex, colons allowed) presents.
func androidOrigin(fp string) (string, bool) {
	b, err := hex.DecodeString(strings.ReplaceAll(fp, ":", ""))
	if err != nil || len(b) != sha256.Size {
		return "", false
	}
	return androidOriginPrefix + base64.RawURLEncoding.EncodeToString(b), true
}

const androidOriginPrefix = "android:apk-key-hash:"

// androidOrigins is the origin of every usable configured certificate.
func androidOrigins(certs []string) []string {
	var out []string
	for _, fp := range certs {
		if o, ok := androidOrigin(fp); ok {
			out = append(out, o)
		}
	}
	return out
}

// NativeOrigin is the origin the mobile admin app presents on platform
// ("ios" or "android"); false for any other platform or no usable certificate.
func NativeOrigin(rpID, platform string, androidCertSHA256 []string) (string, bool) {
	switch {
	case rpID == "":
		return "", false
	case platform == "ios":
		return "https://" + rpID, true
	case platform == "android":
		// The first usable certificate's origin marks the ceremony as Android;
		// the ceremony then accepts every configured certificate.
		if o := androidOrigins(androidCertSHA256); len(o) > 0 {
			return o[0], true
		}
	}
	return "", false
}
