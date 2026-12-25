import { readFileSync } from "node:fs";
import path from "node:path";

import { test, expect } from "@playwright/test";

import { SUPPORTED_SHIPPING_COUNTRY_CODES } from "@repo/ui/shipping-countries";

import { COUNTRY_ZONES, storeTimezone } from "../../lib/geo/timezone";

test("country default when the browser is somewhere else", () => {
  // sugarcoat: India store that signed up as America/Chicago.
  expect(storeTimezone("IN", "America/Chicago")).toBe("Asia/Kolkata");
  expect(storeTimezone("AU", "Europe/London")).toBe("Australia/Sydney");
});

test("browser zone wins inside a multi-zone country", () => {
  expect(storeTimezone("AU", "Australia/Perth")).toBe("Australia/Perth");
  expect(storeTimezone("US", "America/Los_Angeles")).toBe("America/Los_Angeles");
  expect(storeTimezone("IN", "Asia/Calcutta")).toBe("Asia/Calcutta");
});

test("unknown country keeps the browser zone, else UTC", () => {
  expect(storeTimezone("ZZ", "Europe/Oslo")).toBe("Europe/Oslo");
  expect(storeTimezone("", "")).toBe("UTC");
});

test("every zone onboarding can pick is seeded (stores.timezone is a foreign key)", () => {
  const seed = JSON.parse(
    readFileSync(path.resolve(__dirname, "../../../../services/marketplace-api/internal/platform/seed/locations.json"), "utf8"),
  ) as { timezones: { id: string }[] };
  const seeded = new Set(seed.timezones.map((t) => t.id));
  const missing = [...Object.values(COUNTRY_ZONES).flat(), "UTC"].filter((z) => !seeded.has(z));
  expect(missing).toEqual([]);
});

test("every sign-up country has a default zone", () => {
  const missing = [...SUPPORTED_SHIPPING_COUNTRY_CODES].filter((c) => !COUNTRY_ZONES[c]);
  expect(missing).toEqual([]);
});

test("every sign-up country is in the platform locations seed", () => {
  // The form only lists seeded countries, so a missing row hides the country.
  const seed = JSON.parse(
    readFileSync(path.resolve(__dirname, "../../../../services/marketplace-api/internal/platform/seed/locations.json"), "utf8"),
  ) as { countries: { code: string }[] };
  const seeded = new Set(seed.countries.map((c) => c.code));
  expect([...SUPPORTED_SHIPPING_COUNTRY_CODES].filter((c) => !seeded.has(c))).toEqual([]);
});
