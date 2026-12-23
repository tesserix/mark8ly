import { expect, test } from "@playwright/test";
import { existsSync, readFileSync, statSync } from "node:fs";
import path from "node:path";

/**
 * Guards the homepage's shape: six sections, the film in the hero, and no
 * links or structured data pointing at things the page no longer has.
 * Source scans, like homepage-static-render.spec.ts, so they run without
 * a browser or a running stack.
 */
const REPO_ROOT = path.join(__dirname, "../../../..");
const HOMEPAGE = "apps/onboarding/app/page.tsx";

function read(rel: string): string {
  return readFileSync(path.join(REPO_ROOT, rel), "utf8");
}

// Comments name the removed sections to explain why they went.
function codeOnly(source: string): string {
  return source
    .replace(/\{\/\*[\s\S]*?\*\/\}/g, "")
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/^\s*\/\/.*$/gm, "");
}

test("main renders the six sections in order", () => {
  const src = codeOnly(read(HOMEPAGE));
  const main = src.slice(src.indexOf('<main id="main">'), src.indexOf("</main>"));
  const tags = [...main.matchAll(/<([A-Z]\w+)/g)].map((m) => m[1]);
  expect(tags).toEqual([
    "Hero", "HowItWorks", "Testimonials", "Pricing", "Faq", "FinalCta",
  ]);
});

test("removed sections leave no code behind", () => {
  const src = codeOnly(read(HOMEPAGE));
  for (const name of ["Tour", "Features", "FeaturePlate", "FEATURES", "Manifesto", "Comparison"]) {
    expect(src, name).not.toMatch(new RegExp(`\\b${name}\\b`));
  }
});

test("nav links point at an anchor the homepage has", () => {
  expect(codeOnly(read(HOMEPAGE))).toContain('id="how-it-works"');
  for (const rel of [
    "apps/onboarding/components/marketing/Header.tsx",
    "apps/onboarding/components/marketing/Footer.tsx",
  ]) {
    const src = read(rel);
    expect(src, rel).not.toContain("/#features");
    expect(src, rel).not.toContain("/#compare");
    expect(src, rel).toContain('{ href: "/#how-it-works", label: "How it works" }');
  }
});

test("every public asset the homepage names exists", () => {
  const src = codeOnly(read(HOMEPAGE));
  const paths = [...src.matchAll(/["'`}](\/(?:video|screens|steps)\/[\w.-]+)/g)].map((m) => m[1] as string);
  expect(paths.length).toBeGreaterThan(0);
  for (const p of paths) {
    expect(existsSync(path.join(REPO_ROOT, "apps/onboarding/public", p)), p).toBe(true);
  }
});

test("the hero carries the video and never the demo store", () => {
  const src = codeOnly(read(HOMEPAGE));
  const hero = src.slice(src.indexOf("function Hero()"), src.indexOf("function HowItWorks()"));
  expect(hero).toContain('<source src="/video/mark8ly-guided-onboarding-v4.mp4" type="video/mp4" />');
  expect(hero).toContain('poster="/video/mark8ly-guided-onboarding-v4.jpg"');
  expect(hero).toContain('preload="metadata"');
  expect(hero).toMatch(/^\s*controls$/m);
  expect(hero).not.toMatch(/autoplay/i);
  expect(hero).not.toMatch(/bondi/i);
  expect(hero).not.toContain("<Image");
  expect(hero).toContain("See an example shop");
  expect(hero).toContain('<p className="mt-5 text-base text-foreground">{HERO.terms}</p>');
  expect(hero).toContain("How it works · 67-second video");
  expect(hero).not.toContain("▶");
});

test("each how-it-works step is one short line", () => {
  const src = codeOnly(read(HOMEPAGE));
  expect(src).toContain('body: "Photos, prices and stock."');
  expect(src).toContain('body: "Send customers your shop link."');
  expect(src).toContain('body: "Orders land in your dashboard, paid and ready to pack."');
  expect(src).not.toContain("Connect your payment provider");
});

test("captions are available without covering the narrated film by default", () => {
  const src = codeOnly(read(HOMEPAGE));
  const track = src.slice(src.indexOf("<track"), src.indexOf("/>", src.indexOf("<track")));
  expect(track).toContain('src="/video/mark8ly-guided-onboarding-v4.en.vtt"');
  expect(track).not.toMatch(/\bdefault\b/);
});

test("the structured data describes the new film", () => {
  const src = codeOnly(read(HOMEPAGE));
  expect(src).toContain('name: "How Mark8ly works"');
  expect(src).toContain('duration: "PT67S"');
  expect(src).not.toContain('duration: "PT1M"');
  expect(src).toContain("How it works · 67-second video");
  expect(src).toContain('contentUrl: `${SITE_URL}/video/mark8ly-guided-onboarding-v4.mp4`');
  expect(src).toContain('thumbnailUrl: `${SITE_URL}/video/mark8ly-guided-onboarding-v4.jpg`');
});

test("the film stays small and the captions never name the demo store", () => {
  const dir = path.join(REPO_ROOT, "apps/onboarding/public/video");
  // Shipped as delivered so its C2PA content credentials survive (owner, 24 Dec); re-encoding strips them.
  expect(statSync(path.join(dir, "mark8ly-guided-onboarding-v4.mp4")).size).toBeLessThanOrEqual(20 * 1024 * 1024);
  const captions = readFileSync(path.join(dir, "mark8ly-guided-onboarding-v4.en.vtt"), "utf8");
  expect(captions).toMatch(/^WEBVTT\n/);
  expect(captions).toContain("The Mark8ly team will help you set it up, free.");
  expect(captions).toContain("and Mark8ly doesn’t take a cut.");
  expect(captions).not.toMatch(/bondi|demo/i);
});

test("the film says its guide is AI-generated and keeps the old claims out", () => {
  const src = codeOnly(read(HOMEPAGE));
  expect(src).toContain("Prutha is Mark8ly&apos;s AI-generated guide. Screens are from a Mark8ly demo store, edited for clarity.");
  expect(src).toContain('aria-label="How Mark8ly works: free help setting up your shop, the four steps to get started, and 90 days free"');
  expect(src).not.toMatch(/AI agents in development|mobile apps coming soon/);
});

test("small grey print meets 4.5:1 contrast on the page background", () => {
  const hex = (css: string, name: string): string => {
    const m = css.match(new RegExp(`--${name}:\\s*(#[0-9A-Fa-f]{6})`));
    expect(m, `--${name} as a hex value`).not.toBeNull();
    return m![1] as string;
  };
  const luminance = (h: string): number => {
    const [r, g, b] = [1, 3, 5]
      .map((i) => parseInt(h.slice(i, i + 2), 16) / 255)
      .map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)) as [number, number, number];
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  const text = luminance(hex(read("apps/onboarding/app/globals.css"), "foreground-tertiary"));
  const page = luminance(hex(read("packages/ui/src/styles/mark8ly-tokens.css"), "paper-200"));
  expect((page + 0.05) / (text + 0.05)).toBeGreaterThanOrEqual(4.5);
});
