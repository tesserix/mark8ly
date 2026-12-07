import { afterEach, describe, expect, it, vi } from "vitest";
import { showGoogleSignIn } from "./auth-provider";

afterEach(() => vi.unstubAllEnvs());

describe("showGoogleSignIn", () => {
  it.each([
    ["", "", true],
    ["", "true", true],
    ["cognito", "", false],
    ["cognito", "false", false],
    ["cognito", "true", true],
  ])("provider=%j flag=%j -> %s", (provider, flag, want) => {
    vi.stubEnv("NEXT_PUBLIC_AUTH_PROVIDER", provider);
    vi.stubEnv("NEXT_PUBLIC_GOOGLE_SIGNIN", flag);
    expect(showGoogleSignIn()).toBe(want);
  });
});
