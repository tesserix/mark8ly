import { describe, expect, it } from "vitest";

import { allowed, renderEmail } from "./cognito-email-sender";

describe("cognito-email-sender", () => {
  it("renders the branded reset email with the decrypted code", () => {
    const msg = renderEmail(
      "sellers",
      { triggerSource: "CustomEmailSender_ForgotPassword", request: { userAttributes: { email: "a@x.com" } } },
      "123456",
    );
    expect(msg?.html).toContain("123456");
    expect(msg?.subject).toBeTruthy();
  });

  it("sends nothing for triggers it does not handle", () => {
    const ev = { triggerSource: "CustomEmailSender_AdminCreateUser", request: { userAttributes: { email: "a@x.com" } } };
    expect(renderEmail("sellers", ev, "1")).toBeNull();
  });

  it("allowlist: empty allows all, otherwise exact case-insensitive match", () => {
    expect(allowed("a@x.com", "")).toBe(true);
    expect(allowed("A@X.com", "b@x.com, a@x.com")).toBe(true);
    expect(allowed("c@x.com", "b@x.com,a@x.com")).toBe(false);
  });
});
