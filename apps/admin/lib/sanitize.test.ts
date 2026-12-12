import { describe, expect, it } from "vitest";
import { sanitizeRichHtml } from "./sanitize";

describe("sanitizeRichHtml", () => {
  it("keeps allowed formatting, links and heading anchors", () => {
    const html =
      '<h2 id="setup">Setup</h2><p>Read <a href="https://mark8ly.com/help" target="_blank" rel="noopener">the guide</a> or <a href="#setup">jump</a>.</p><ul><li><strong>a</strong></li></ul>';
    expect(sanitizeRichHtml(html)).toBe(html);
  });

  it("removes scripts, styles and embedded frames with their content", () => {
    const out = sanitizeRichHtml(
      '<p>ok</p><script>alert(1)</script><style>p{}</style><iframe src="https://x">fallback</iframe><form><input></form>',
    );
    expect(out).toBe("<p>ok</p>");
  });

  it("removes event handler attributes", () => {
    const out = sanitizeRichHtml('<img src="https://cdn.mark8ly.com/a.png" onerror="alert(1)" alt="a">');
    expect(out).toBe('<img src="https://cdn.mark8ly.com/a.png" alt="a" />');
  });

  it("drops javascript: and data: URLs", () => {
    const out = sanitizeRichHtml(
      '<a href="javascript:alert(1)">x</a><a href="JaVaScRiPt:alert(1)">y</a><img src="data:text/html;base64,PHNjcmlwdD4=">',
    );
    expect(out).not.toMatch(/javascript/i);
    expect(out).not.toMatch(/data:/i);
  });

  it("drops attributes outside the allowlist", () => {
    expect(sanitizeRichHtml('<p style="color:red" data-x="1">t</p>')).toBe("<p>t</p>");
  });
});
