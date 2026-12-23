import { expect, test } from "@playwright/test";

import { MAINTENANCE_OPEN, fetchMaintenance } from "@repo/ui/maintenance";
import { SIGNUPS_PAUSED, signupPaused } from "../../lib/maintenance";

/** Maintenance mode (#1576): the sign-up page's paused state. */
const now = new Date("2026-12-24T12:00:00Z");
const on = (surfaces: string[], ends_at: string | null = null) => ({ active: true, surfaces, message: null, ends_at });

test("sign-up pauses while onboarding is in maintenance", () => {
  expect(signupPaused(on(["onboarding"]), now)).toEqual({ text: SIGNUPS_PAUSED, eta: null });
  expect(SIGNUPS_PAUSED).toBe("New sign-ups are paused for planned maintenance. Please try again soon.");
});

test("shows when it should reopen, and that it is late once ends_at has passed", () => {
  expect(signupPaused(on(["onboarding"], "2026-12-24T14:00:00Z"), now)?.eta).toBe(
    "Expected back around Dec 24, 2:00 PM UTC.",
  );
  expect(signupPaused(on(["onboarding"], "2026-12-24T11:00:00Z"), now)?.eta).toContain("longer than expected");
});

test("stays open for other surfaces and when off", () => {
  expect(signupPaused(on(["storefront", "admin"]), now)).toBeNull();
  expect(signupPaused(MAINTENANCE_OPEN, now)).toBeNull();
});

test("fails open when the state cannot be read", async () => {
  // Nothing listens on port 9; the fetch fails and reads as open.
  expect(signupPaused(await fetchMaintenance("http://127.0.0.1:9/api/v1/maintenance"), now)).toBeNull();
});
