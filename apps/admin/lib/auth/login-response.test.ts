import { describe, it, expect } from "vitest";
import { loginErrorMessage, parseLoginResponse } from "./login-response";

describe("parseLoginResponse", () => {
  it("reads the nested success envelope", () => {
    expect(parseLoginResponse({ data: { uid: "u1", email: "a@b.test", tenant_id: "t1" } }))
      .toEqual({ kind: "complete", uid: "u1", email: "a@b.test", tenantId: "t1" });
  });

  it("reads mfa_required from INSIDE data, not the top level", () => {
    // Regression guard: #493/#502 were caused by reading the wrong level.
    expect(parseLoginResponse({ data: { uid: "u1", email: "a@b.test", tenant_id: "t1", mfa_required: true } }))
      .toEqual({ kind: "mfa_required" });
  });

  it("reads email_otp_required from INSIDE data", () => {
    expect(parseLoginResponse({ data: { uid: "u1", email: "a@b.test", tenant_id: "t1", email_otp_required: true } }))
      .toEqual({ kind: "email_otp_required" });
  });

  it("throws on an unrecognisable body rather than guessing", () => {
    expect(() => parseLoginResponse({ something: "else" })).toThrow();
    expect(() => parseLoginResponse({})).toThrow();
    expect(() => parseLoginResponse(null)).toThrow();
  });

  it("does not treat a false flag as a step-up", () => {
    expect(parseLoginResponse({ data: { uid: "u1", email: "a@b.test", tenant_id: "t1", mfa_required: false } }).kind)
      .toBe("complete");
  });

  it("honours mfa_required at the top level even with uid/tenant_id present (flags at either level)", () => {
    // Regression: a nesting change must not silently complete a login with a factor outstanding.
    const out = parseLoginResponse({
      uid: "u1",
      tenant_id: "t1",
      email: "a@b.test",
      mfa_required: true,
    });
    expect(out.kind).toBe("mfa_required");
  });

  it("honours email_otp_required at the top level even with uid/tenant_id present (flags at either level)", () => {
    const out = parseLoginResponse({
      uid: "u1",
      tenant_id: "t1",
      email: "a@b.test",
      email_otp_required: true,
    });
    expect(out.kind).toBe("email_otp_required");
  });

  it("reads the /auth/otp/verify top-level shape as complete", () => {
    expect(parseLoginResponse({ uid: "u1", tenant_id: "t1" }))
      .toEqual({ kind: "complete", uid: "u1", tenantId: "t1" });
  });

  it("does not treat a false flag at the top level as a step-up", () => {
    expect(parseLoginResponse({ uid: "u1", tenant_id: "t1", email: "a@b.test", mfa_required: false }).kind).toBe("complete");
  });

  it("fails closed on a step-up it has no screen for, even with an identity present", () => {
    expect(() =>
      parseLoginResponse({ data: { uid: "u1", tenant_id: "t1", totp_required: true } }),
    ).toThrow();
    expect(() =>
      parseLoginResponse({ uid: "u1", tenant_id: "t1", handoff_url: "https://example.test/ui" }),
    ).toThrow();
  });
});

describe("loginErrorMessage", () => {
  it.each([
    ["invalid_credentials", "Incorrect email or password."],
    ["not_confirmed", "Your email address isn't confirmed yet. Check your inbox for the confirmation email, then sign in."],
    ["reset_required", "You need to reset your password before you can sign in. Use “Forgot password?” to choose a new one."],
    ["too_many_attempts", "Too many sign-in attempts. Wait a few minutes, then try again."],
  ])("gives %s its own message", (code, message) => {
    expect(loginErrorMessage(code)).toBe(message);
  });

  it("returns undefined for a code it does not know", () => {
    expect(loginErrorMessage("something_else")).toBeUndefined();
  });
});
