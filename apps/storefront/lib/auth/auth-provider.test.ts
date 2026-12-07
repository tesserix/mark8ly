import { afterEach, describe, expect, it, vi } from "vitest";
import { cognitoGoogleSignIn } from "./auth-provider";

afterEach(() => vi.unstubAllEnvs());

describe("cognitoGoogleSignIn", () => {
  it.each([
    ["", false],
    ["false", false],
    ["true", true],
  ])("flag=%j -> %s", (flag, want) => {
    vi.stubEnv("NEXT_PUBLIC_GOOGLE_SIGNIN", flag);
    expect(cognitoGoogleSignIn()).toBe(want);
  });
});
