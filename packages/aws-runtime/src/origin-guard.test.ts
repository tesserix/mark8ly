import { afterEach, expect, test, vi } from "vitest";
import { isTrustedOrigin } from "./origin-guard";
afterEach(() => vi.unstubAllEnvs());
test("denies missing, incorrect and unconfigured origin proofs when required", async () => {
  vi.stubEnv("ORIGIN_GUARD_REQUIRED", "true");
  vi.stubEnv("ORIGIN_GUARD_SECRET", "synthetic-origin-secret");
  expect(await isTrustedOrigin(new Headers())).toBe(false);
  expect(
    await isTrustedOrigin(new Headers({ "x-mark8ly-origin": "incorrect" })),
  ).toBe(false);
  expect(
    await isTrustedOrigin(
      new Headers({ "x-mark8ly-origin": "synthetic-origin-secret" }),
    ),
  ).toBe(true);
  vi.stubEnv("ORIGIN_GUARD_SECRET", "");
  expect(
    await isTrustedOrigin(
      new Headers({ "x-mark8ly-origin": "synthetic-origin-secret" }),
    ),
  ).toBe(false);
});
test("local development has no edge credential requirement", async () => {
  vi.stubEnv("ORIGIN_GUARD_REQUIRED", "");
  expect(await isTrustedOrigin(new Headers())).toBe(true);
});
