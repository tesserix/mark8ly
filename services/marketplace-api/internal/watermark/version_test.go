package watermark

import (
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/branding"
)

func baseInputs() (Settings, Mark) {
	s := Settings{Mark: "logo", Placement: "centre", Size: "medium", Color: "original", Direction: "diagonal", Opacity: 40}
	m := Mark{Kind: "logo", Value: "https://cdn.example.com/logo.png"}
	return s, m
}

func with(s Settings, f func(*Settings)) Settings { f(&s); return s }

func TestVersionChangesWithEachInput(t *testing.T) {
	s, m := baseInputs()
	base := Version(s, m, "src-1")

	require.Equal(t, base, Version(s, m, "src-1"), "identical inputs must give identical versions")

	cases := map[string]string{
		"opacity":    Version(with(s, func(x *Settings) { x.Opacity = 41 }), m, "src-1"),
		"placement":  Version(with(s, func(x *Settings) { x.Placement = "repeated" }), m, "src-1"),
		"size":       Version(with(s, func(x *Settings) { x.Size = "large" }), m, "src-1"),
		"color":      Version(with(s, func(x *Settings) { x.Color = "dark" }), m, "src-1"),
		"direction":  Version(with(s, func(x *Settings) { x.Direction = "vertical" }), m, "src-1"),
		"mark kind":  Version(s, Mark{Kind: "name", Value: "Sugarcoat"}, "src-1"),
		"logo url":   Version(s, Mark{Kind: "logo", Value: "https://cdn.example.com/other.png"}, "src-1"),
		"source key": Version(s, m, "src-2"),
	}
	seen := map[string]string{base: "base"}
	for name, v := range cases {
		require.NotEqual(t, base, v, "changing %s must change the version", name)
		if prev, dup := seen[v]; dup {
			t.Fatalf("%s and %s produced the same version", name, prev)
		}
		seen[v] = name
	}

	// Store name only feeds the version through a name mark.
	nameA := Version(s, Mark{Kind: "name", Value: "Sugarcoat"}, "src-1")
	nameB := Version(s, Mark{Kind: "name", Value: "Facade Factory"}, "src-1")
	require.NotEqual(t, nameA, nameB, "changing store name must change a name-mark version")
}

func TestVersionIsTwelveHex(t *testing.T) {
	s, m := baseInputs()
	require.Regexp(t, regexp.MustCompile(`^[0-9a-f]{12}$`), Version(s, m, "src-1"))
}

func TestEffectiveMarkFallsBackToNameWithoutLogo(t *testing.T) {
	b := &branding.StoreBranding{WatermarkMark: "logo", LogoURL: nil}
	require.Equal(t, Mark{Kind: "name", Value: "Sugarcoat"}, EffectiveMark(b, "Sugarcoat"))

	blank := "  "
	b.LogoURL = &blank
	require.Equal(t, Mark{Kind: "name", Value: "Sugarcoat"}, EffectiveMark(b, "Sugarcoat"))

	logo := "https://cdn.example.com/logo.png"
	b.LogoURL = &logo
	require.Equal(t, Mark{Kind: "logo", Value: logo}, EffectiveMark(b, "Sugarcoat"))
}

func TestRoutePathRoundTrip(t *testing.T) {
	id := uuid.NewString()
	ver := "abcdef123456"
	for _, kind := range []string{KindProduct, KindMockup} {
		p := RoutePath(kind, id, ver)
		require.Equal(t, "/media/"+kind+"/"+id+"/"+ver, p)

		gotKind, gotID, gotVer, ok := ParseRoutePath(p)
		require.True(t, ok)
		require.Equal(t, kind, gotKind)
		require.Equal(t, id, gotID)
		require.Equal(t, ver, gotVer)
	}

	_, _, _, ok := ParseRoutePath(RoutePath(KindProduct, id, ver) + "?w=800")
	require.True(t, ok, "query string must be ignored")
}

func TestParseRoutePathRejects(t *testing.T) {
	id := uuid.NewString()
	for _, p := range []string{
		"/media/x/" + id + "/abcdefabcdef",
		"/media/p/not-a-uuid/abcdefabcdef",
		"/media/p/" + id + "/ABC",
		"https://storage.googleapis.com/b/k",
	} {
		_, _, _, ok := ParseRoutePath(p)
		require.False(t, ok, "expected rejection for %q", p)
	}
}
