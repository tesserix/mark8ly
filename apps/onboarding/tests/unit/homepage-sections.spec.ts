import { expect, test } from "@playwright/test";
import { existsSync, readFileSync } from "node:fs";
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
