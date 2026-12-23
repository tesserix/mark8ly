package campaign

import (
	"strings"
	"testing"
)

func TestRenderCampaignText_KeepsApostrophesAndAmpersands(t *testing.T) {
	out, err := RenderCampaignText("Sale", "<p>You&#39;ve waited &amp; it&#39;s here</p>", CampaignTheme{StoreName: "Tom's & Co"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"You've waited & it's here", "Tom's & Co"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "&#39;") || strings.Contains(out, "&amp;") {
		t.Errorf("HTML entities leaked into plain text:\n%s", out)
	}
}
