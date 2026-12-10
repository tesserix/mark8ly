import { defineConfig, devices } from "@playwright/test";

export default defineConfig({
  testDir: "./tests/e2e",
  testMatch: "cli-browser-login.spec.ts",
  workers: 1,
  retries: 0,
  timeout: 60_000,
  expect: { timeout: 15_000 },
  reporter: "list",
  use: {
    ignoreHTTPSErrors: true,
    launchOptions: { executablePath: process.env.MARK8LY_CHROMIUM_PATH },
    ...devices["Desktop Chrome"],
    screenshot: "only-on-failure",
    trace: "off",
  },
});
