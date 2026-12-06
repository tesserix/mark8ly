package branding

import (
	"strings"
	"testing"
)

func TestSanitizeCSS_KeepsOurMediaHostsOnly(t *testing.T) {
	for _, keep := range []string{
		"https://storage.googleapis.com/b/tenants/t/x.png",
		"https://cdn.mark8ly.com/tenants/t/x.png",
		"https://cdn.dev.mark8ly.com/tenants/t/x.png",
	} {
		if got := SanitizeCSS(`body{background:url("` + keep + `")}`); !strings.Contains(got, keep) {
			t.Errorf("stripped our own media %s: %s", keep, got)
		}
	}
	for _, drop := range []string{
		"https://cdn.mark8ly.com.evil.com/x.png",
		"https://evil.com/cdn.mark8ly.com/x.png",
	} {
		if got := SanitizeCSS(`body{background:url(` + drop + `)}`); strings.Contains(got, drop) {
			t.Errorf("kept a foreign url %s: %s", drop, got)
		}
	}
}
