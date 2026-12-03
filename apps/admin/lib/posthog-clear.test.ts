import { afterEach, describe, expect, it } from "vitest";

import { clearLegacyPostHogStorage } from "./posthog";

const KEY = "phc_test";
const NAME = `ph_${KEY}_posthog`;

afterEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  document.cookie = `${NAME}=; Max-Age=0; Path=/`;
  document.cookie = "keep_me=; Max-Age=0; Path=/";
});

describe("clearLegacyPostHogStorage", () => {
  it("removes the old PostHog cookie and storage, and nothing else", () => {
    document.cookie = `${NAME}=old; Path=/`;
    document.cookie = "keep_me=1; Path=/";
    localStorage.setItem(NAME, "old");
    localStorage.setItem("mark8ly:acquisition:v1", "{}");
    sessionStorage.setItem(NAME, "old");

    clearLegacyPostHogStorage(KEY);

    expect(document.cookie).not.toContain(NAME);
    expect(document.cookie).toContain("keep_me=1");
    expect(localStorage.getItem(NAME)).toBeNull();
    expect(localStorage.getItem("mark8ly:acquisition:v1")).toBe("{}");
    expect(sessionStorage.getItem(NAME)).toBeNull();
  });

  it("is harmless when nothing was stored", () => {
    expect(() => clearLegacyPostHogStorage(KEY)).not.toThrow();
  });
});
