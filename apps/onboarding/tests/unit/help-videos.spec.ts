import { expect, test } from "@playwright/test";
import { readFileSync } from "node:fs";
import path from "node:path";
import { helpVideoJsonLd } from "../../lib/help-videos";
import type { HowToVideo } from "../../../../packages/ui/src/howto/videos";

const video = (over: Partial<HowToVideo>): HowToVideo => ({
  id: "add-product", order: 1, title: "Add your first product", summary: "Add a photo.",
  seconds: 60, recorded: true, uploaded: "2026-12-14", checklistKeys: [], placements: [], screen: "/",
  ...over,
});

test("one VideoObject per video with matching duration and absolute urls", () => {
  const out = helpVideoJsonLd([video({}), video({ id: "share-link", seconds: 30, uploaded: undefined })]);
  expect(out).toHaveLength(2);
  expect(out[0]).toMatchObject({
    "@type": "VideoObject",
    name: "Add your first product",
    description: "Add a photo.",
    thumbnailUrl: "https://mark8ly.com/video/howto/add-product.jpg",
    contentUrl: "https://mark8ly.com/video/howto/add-product.mp4",
    duration: "PT60S",
    uploadDate: "2026-12-14",
  });
  expect(out[1]?.duration).toBe("PT30S");
  expect("uploadDate" in (out[1] ?? {})).toBe(false);
});

test("no videos gives no JSON-LD entries", () => {
  expect(helpVideoJsonLd([])).toEqual([]);
});

test("help page lists recorded videos above the FAQ, same-origin player, hidden when empty", () => {
  const src = readFileSync(path.join(__dirname, "../../app/help/page.tsx"), "utf8");
  expect(src).toContain("recordedVideos()");
  expect(src).toContain("<HowToPlayer");
  expect(src).toContain('base=""');
  expect(src).toContain("minutesOnly(");
  expect(src).toContain("Watch how it works");
  expect(isGated(src)).toBe(true);
  expect(src.indexOf("Watch how it works")).toBeLessThan(src.indexOf("CATEGORIES.map"));
  expect(src).toContain("helpVideoJsonLd(videos)");
});

// Both the section and the JSON-LD script must sit behind the guard, and
// the section's guard must come before the player.
function isGated(src: string): boolean {
  return (
    (src.match(/videos\.length > 0 &&/g) ?? []).length === 2 &&
    /videos\.length > 0 &&[\s\S]*?<HowToPlayer/.test(src) &&
    /videos\.length > 0 &&\s*\(\s*<script[\s\S]*?helpVideoJsonLd\(videos\)/.test(src)
  );
}

test("isGated rejects an ungated copy", () => {
  const real = readFileSync(path.join(__dirname, "../../app/help/page.tsx"), "utf8");
  expect(isGated(real)).toBe(true);
  expect(isGated(real.replace("videos.length > 0 &&", "true &&"))).toBe(false);
  expect(isGated(real.replaceAll("videos.length > 0 &&", "true &&"))).toBe(false);
});
