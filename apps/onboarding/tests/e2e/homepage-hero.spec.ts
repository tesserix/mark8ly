import { test, expect } from "@playwright/test";

test("on a phone, Start free is on the first screen and above the video", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  // Scoped to main: the sticky header has its own "Start free" link, which
  // is always on screen and would make this pass whatever the hero does.
  const cta = page.locator("main").getByRole("link", { name: "Start free" }).first();
  const video = page.locator("main video");
  await expect(cta).toBeInViewport();
  await expect(video).toHaveCount(1);
  const ctaBox = await cta.boundingBox();
  const videoBox = await video.boundingBox();
  expect(ctaBox!.y).toBeLessThan(videoBox!.y);
  await expect(video).toHaveJSProperty("paused", true);
});

test("on a phone, the three steps fit on one screen", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  const steps = page.locator("#how-it-works ol > li");
  await expect(steps).toHaveCount(3);
  const first = await steps.first().boundingBox();
  const last = await steps.last().boundingBox();
  expect(last!.y + last!.height - first!.y).toBeLessThanOrEqual(700);
});
