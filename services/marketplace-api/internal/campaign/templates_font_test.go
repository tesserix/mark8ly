package campaign

import (
	"html/template"
	"strings"
	"testing"
)

// Font stacks contain quotes, which html/template rejects in a CSS
// context unless the value is typed template.CSS ("ZgotmplZ" leaks out).
func TestRenderCampaignHTML_KeepsFontStacks(t *testing.T) {
	theme := CampaignTheme{StoreName: "Acme", HeadingFont: template.CSS(fontFamilyFor("playfair-display", true))}
	html, err := RenderCampaignHTML("Hi", "<p>Body</p>", theme)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(html, "ZgotmplZ") {
		t.Fatal("font-family was sanitised to ZgotmplZ")
	}
	if !strings.Contains(html, "Playfair Display") {
		t.Error("heading font stack missing from html")
	}
}
