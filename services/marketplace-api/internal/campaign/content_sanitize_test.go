package campaign

import (
	"strings"
	"testing"
)

func TestSanitizeContent_KeepsFormattingDropsScripts(t *testing.T) {
	in := `<h2>Big sale</h2><p>Save <strong>20%</strong>. <a href="https://shop.example/sale">Shop now</a></p>` +
		`<script>alert(1)</script><p onclick="x()">&lt;b&gt;literal&lt;/b&gt;</p>`
	out := sanitizeContent(in)
	for _, want := range []string{"<h2>Big sale</h2>", "<strong>20%</strong>", `href="https://shop.example/sale"`, "&lt;b&gt;literal"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	for _, bad := range []string{"<script", "alert(1)", "onclick", "<b>literal"} {
		if strings.Contains(out, bad) {
			t.Errorf("kept %q in %q", bad, out)
		}
	}
}
