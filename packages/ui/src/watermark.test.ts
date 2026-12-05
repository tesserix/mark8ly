import { describe, it, expect } from "vitest";

import { buildWatermarkSvg, isAllowedLogoUrl } from "./watermark";

const base = { width: 1000, height: 800, size: "medium", opacity: 50 } as const;
const clean = (svg: string) => {
  expect(svg).not.toMatch(/NaN|Infinity|undefined/);
  return svg;
};
const logo = { kind: "logo", href: "https://cdn.example/logo.png" } as const;

describe("buildWatermarkSvg", () => {
  it("logo bottom-right medium on 1000x800", () => {
    const svg = buildWatermarkSvg({ ...base, placement: "bottom-right", mark: logo });
    expect(svg).toContain('x="808" y="608" width="160" height="160"');
    expect(svg).toContain('preserveAspectRatio="xMaxYMax meet"');
  });

  it("opacity 30", () => {
    const svg = buildWatermarkSvg({ ...base, opacity: 30, placement: "centre", mark: logo });
    expect(svg).toContain('opacity="0.3"');
  });

  it("text top-left anchors start at margin", () => {
    const svg = buildWatermarkSvg({ ...base, placement: "top-left", mark: { kind: "text", text: "Shop" } });
    expect(svg).toContain('text-anchor="start"');
    expect(svg).toContain('x="32"');
  });

  it("centre logo", () => {
    const svg = buildWatermarkSvg({ ...base, placement: "centre", mark: logo });
    expect(svg).toContain('x="420" y="320"');
  });

  it("repeated uses a rotated pattern", () => {
    const svg = buildWatermarkSvg({ ...base, placement: "repeated", mark: { kind: "text", text: "Shop" } });
    expect(svg).toContain("<pattern");
    expect(svg).toContain("rotate(-30)");
    expect(svg).toContain('fill="url(#wm)"');
  });

  it("escapes text", () => {
    const svg = buildWatermarkSvg({
      ...base,
      placement: "centre",
      mark: { kind: "text", text: "Tom & Jerry's <Shop>" },
    });
    expect(svg).toContain("Tom &amp; Jerry&apos;s &lt;Shop&gt;");
    expect(svg).not.toContain("<Shop>");
  });

  it("a logo href cannot break out of the attribute", () => {
    const svg = buildWatermarkSvg({
      ...base,
      placement: "centre",
      mark: { kind: "logo", href: 'x" onload="alert(1)' },
    });
    expect(svg).toContain('href="x&quot; onload=&quot;alert(1)"');
    expect(svg).not.toContain('" onload=');
  });

  it("long name stays inside", () => {
    const svg = buildWatermarkSvg({
      ...base,
      placement: "top-left",
      mark: { kind: "text", text: "a".repeat(60) },
    });
    const fs = Number(/font-size="([\d.]+)"/.exec(svg)![1]);
    expect(fs * 60 * 0.6).toBeLessThanOrEqual(800);
  });

  it("coerces string and zero dimensions and clamps opacity", () => {
    const svg = buildWatermarkSvg({
      ...base,
      width: '1" onload="x' as unknown as number,
      height: 0,
      opacity: 999,
      placement: "centre",
      mark: logo,
    });
    expect(svg).toContain('width="1" height="1" viewBox="0 0 1 1"');
    expect(svg).toContain('opacity="0.6"');
    expect(svg).not.toMatch(/NaN|Infinity|onload/);
  });

  it("unknown placement and size fall back to bottom-right medium", () => {
    const svg = buildWatermarkSvg({
      ...base,
      placement: "nope" as never,
      size: "huge" as never,
      mark: logo,
    });
    expect(svg).toContain('x="808" y="608" width="160" height="160"');
  });

  it("rejects non-finite dimensions and opacity", () => {
    const svg = clean(
      buildWatermarkSvg({ ...base, width: Infinity, height: -Infinity, opacity: Infinity, placement: "bottom-right", mark: logo }),
    );
    expect(svg).toContain('width="1" height="1"');
  });

  it("inherited size keys fall back to medium", () => {
    for (const size of ["toString", "__proto__", "constructor"]) {
      const svg = clean(buildWatermarkSvg({ ...base, size: size as never, placement: "bottom-right", mark: logo }));
      expect(svg).toContain('width="160" height="160"');
    }
  });

  it("original colour keeps today's look", () => {
    const text = clean(buildWatermarkSvg({ ...base, placement: "centre", color: "original", mark: { kind: "text", text: "Shop" } }));
    expect(text).toContain('fill="#fff" stroke="#000"');
    const img = clean(buildWatermarkSvg({ ...base, placement: "centre", color: "original", mark: logo }));
    expect(img).not.toContain("filter");
    expect(buildWatermarkSvg({ ...base, placement: "centre", mark: logo })).toBe(img);
  });

  it("white and dark recolour text without a stroke and silhouette the logo", () => {
    for (const [color, hex] of [["white", "#ffffff"], ["dark", "#1a1a1a"]] as const) {
      const text = clean(buildWatermarkSvg({ ...base, placement: "repeated", color, mark: { kind: "text", text: "Shop" } }));
      expect(text).toContain(`fill="${hex}"`);
      expect(text).not.toContain("stroke");
      const img = clean(buildWatermarkSvg({ ...base, placement: "centre", color, mark: logo }));
      expect(img).toContain(`<feFlood flood-color="${hex}"/><feComposite in2="SourceAlpha" operator="in"/>`);
      expect(img).toContain('filter="url(#wmc)"');
    }
  });

  it("direction sets the repeated pattern rotation", () => {
    const rep = (direction?: unknown) =>
      clean(buildWatermarkSvg({ ...base, placement: "repeated", direction: direction as never, mark: { kind: "text", text: "Shop" } }));
    expect(rep("diagonal")).toContain('patternTransform="rotate(-30)"');
    expect(rep("horizontal")).not.toContain("patternTransform");
    expect(rep("vertical")).toContain('patternTransform="rotate(-90)"');
    expect(rep()).toBe(rep("diagonal"));
  });

  it("unknown or inherited colour and direction fall back to defaults", () => {
    for (const bad of ["toString", "__proto__", "red", 7]) {
      const svg = clean(
        buildWatermarkSvg({ ...base, placement: "repeated", color: bad as never, direction: bad as never, mark: logo }),
      );
      expect(svg).toBe(buildWatermarkSvg({ ...base, placement: "repeated", mark: logo }));
    }
  });
});

describe("isAllowedLogoUrl", () => {
  it.each([
    ["https://storage.googleapis.com/b/x.png", true],
    ["https://bucket.storage.googleapis.com/x.png", true],
    ["https://cdn.mark8ly.com/x.png", true],
    ["https://cdn.dev.mark8ly.com/x.png", true],
    ["https://evil.dev.mark8ly.com/x.png", false],
    ["http://cdn.mark8ly.com/x.png", false],
    ["https://cdn.mark8ly.com:8443/x.png", false],
    ["https://evilstorage.googleapis.com/x.png", false],
    ["https://storage.googleapis.com@evil.test/x.png", false],
    ["http://169.254.169.254/x.png", false],
    ["not a url", false],
  ])("%s -> %s", (u, want) => expect(isAllowedLogoUrl(u)).toBe(want));

  it("allows local dev hosts only when the caller allows them", () => {
    expect(isAllowedLogoUrl("http://localhost:4443/x.png", true)).toBe(true);
    expect(isAllowedLogoUrl("http://fake-gcs-server:4443/x.png", true)).toBe(true);
    expect(isAllowedLogoUrl("http://localhost:4443/x.png")).toBe(false);
    expect(isAllowedLogoUrl("http://fake-gcs-server:4443/x.png")).toBe(false);
  });
});
