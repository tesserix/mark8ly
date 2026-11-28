// Package watermark holds the pure rules for product image watermarks: the
// version hash that addresses a rendered image, and the public route shape.
package watermark

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/branding"
)

// RendererVersion is bumped whenever the drawing changes, which re-addresses every image.
const RendererVersion = "1"

const (
	KindProduct = "p"
	KindMockup  = "m"
)

var versionPattern = regexp.MustCompile(`^[0-9a-f]{12}$`)

type Settings struct {
	Mark, Placement, Size, Color, Direction string
	Opacity                                 int
}

func SettingsFrom(b *branding.StoreBranding) Settings {
	return Settings{
		Mark:      b.WatermarkMark,
		Placement: b.WatermarkPlacement,
		Size:      b.WatermarkSize,
		Opacity:   b.WatermarkOpacity,
		Color:     b.WatermarkColor,
		Direction: b.WatermarkDirection,
	}
}

// Mark is what gets drawn: the store logo (Value is its URL) or the store name (Value is the name).
type Mark struct {
	Kind, Value string
}

// EffectiveMark falls back to the name mark when the logo is unset or blank.
func EffectiveMark(b *branding.StoreBranding, storeName string) Mark {
	if b.WatermarkMark == "logo" && b.LogoURL != nil && strings.TrimSpace(*b.LogoURL) != "" {
		return Mark{Kind: "logo", Value: *b.LogoURL}
	}
	return Mark{Kind: "name", Value: storeName}
}

func Version(s Settings, m Mark, sourceKey string) string {
	fields := []string{RendererVersion, s.Mark, s.Placement, strconv.Itoa(s.Opacity), s.Size, s.Color, s.Direction, m.Kind, m.Value, sourceKey}
	sum := sha256.Sum256([]byte(strings.Join(fields, "\n")))
	return hex.EncodeToString(sum[:])[:12]
}

func RoutePath(kind, id, version string) string {
	return "/media/" + kind + "/" + id + "/" + version
}

// ParseRoutePath accepts only the exact shape RoutePath produces; a query string is ignored.
func ParseRoutePath(p string) (kind, id, version string, ok bool) {
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	parts := strings.Split(p, "/")
	if len(parts) != 5 || parts[0] != "" || parts[1] != "media" {
		return "", "", "", false
	}
	kind, id, version = parts[2], parts[3], parts[4]
	if kind != KindProduct && kind != KindMockup {
		return "", "", "", false
	}
	// Canonical form only, so one resource has one URL.
	if u, err := uuid.Parse(id); err != nil || u.String() != id || !versionPattern.MatchString(version) {
		return "", "", "", false
	}
	return kind, id, version, true
}
