import { defineConfig, devices } from "@playwright/test";

/**
 * Playwright config for the onboarding e2e suite.
 *
 * Assumes the local stack (`make dev`) is already up — Postgres,
 * cognito-local, marketplace-api, and the onboarding Next.js server on :4201. The suite
 * never spawns these itself; spawning a full Go/Postgres stack from inside
 * Playwright would couple two unrelated lifecycles and make CI failures
 * harder to debug.
 *
 * Override `BASE_URL` and `API_URL` from the environment if running
 * against a different host (e.g. inside the docker-compose network in
 * CI).
 */
export default defineConfig({
  testDir: "./tests/e2e",
  fullyParallel: false, // golden-path tests share Postgres state
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  workers: 1,
  reporter: process.env.CI ? "github" : "list",
  use: {
    baseURL: process.env.BASE_URL ?? "http://localhost:4201",
    trace: "on-first-retry",
    screenshot: "only-on-failure",
    video: "retain-on-failure",
  },
  projects: [
    {
      name: "chromium",
      use: { ...devices["Desktop Chrome"] },
      testIgnore: /\.mobile\.spec\.ts$/,
    },
    {
      // Phone-sized checks (tesserix/mark8ly#993). Only *.mobile.spec.ts
      // files run here, so the desktop suite is not doubled; those specs
      // set their own exact viewport widths on top of the device profile.
      name: "mobile-chromium",
      use: { ...devices["Pixel 7"] },
      testMatch: /\.mobile\.spec\.ts$/,
    },
  ],
});
