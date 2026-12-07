import { describe, expect, it } from "vitest";

import { googleIdpErrorMessage } from "./google-idp-error-messages";

describe("googleIdpErrorMessage", () => {
  it("returns null when there is no code", () => {
    expect(googleIdpErrorMessage(null)).toBeNull();
    expect(googleIdpErrorMessage(undefined)).toBeNull();
  });

  it("none of the known messages mention internals", () => {
    const codes = ["email_not_verified", "store_not_found", "invalid_host", "invalid_request"];
    for (const code of codes) {
      const message = googleIdpErrorMessage(code)!;
      expect(message.toLowerCase()).not.toContain("auth-bff");
      expect(message.toLowerCase()).not.toContain("marketplace-api");
    }
  });

  it("falls back to a generic (but still honest) message for an unknown code, never echoing the raw code", () => {
    const message = googleIdpErrorMessage("some_internal_code_nobody_wrote_copy_for");

    expect(message).not.toContain("some_internal_code_nobody_wrote_copy_for");
    expect(message).toBe(
      "Something went wrong signing in with Google. Please try again.",
    );
  });
});

describe("googleIdpErrorMessage — known codes", () => {
  it.each([
    ["invalid_code", "That sign-in link expired. Try again."],
    ["invalid_state", "That sign-in link expired. Try again."],
    ["google_failed", "Google sign-in didn't complete. Try again."],
    ["unavailable", "Sign-in is unavailable right now. Try again shortly."],
    ["internal_error", "Sign-in is unavailable right now. Try again shortly."],
  ])("%s", (code, want) => {
    expect(googleIdpErrorMessage(code)).toBe(want);
  });
});
