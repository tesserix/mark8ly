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

  it("reads Zitadel's totp_required from the TOP level, not from data", () => {
    // Zitadel's own TOTP and auth-bff's usermfa gate are different mechanisms
    // returned at different nesting levels. Both must be handled.
    expect(parseLoginResponse({ totp_required: true, session_id: "s1", session_token: "tok" }))
      .toEqual({ kind: "totp_required", sessionId: "s1", sessionToken: "tok" });
  });

  it("reads a handoff", () => {
    expect(parseLoginResponse({ handoff_url: "https://auth.tesserix.app/ui/v2/login", auth_request_id: "V2_1" }))
      .toEqual({ kind: "handoff", handoffUrl: "https://auth.tesserix.app/ui/v2/login" });
  });

  it("carries callback_url through on a completed Zitadel login", () => {
    const out = parseLoginResponse({
      callback_url: "https://admin.mark8ly.com/auth/callback?code=c&state=s",
      data: { uid: "u1", email: "a@b.test", tenant_id: "t1" },
    });
    expect(out).toEqual({
      kind: "complete", uid: "u1", email: "a@b.test", tenantId: "t1",
      callbackUrl: "https://admin.mark8ly.com/auth/callback?code=c&state=s",
    });
  });

  it("prefers a step-up over completion when both are somehow present", () => {
    // Fail closed: never treat a login as done while a factor is outstanding.
    const out = parseLoginResponse({
      callback_url: "https://admin.mark8ly.com/auth/callback?code=c",
      data: { uid: "u1", email: "a@b.test", tenant_id: "t1", mfa_required: true },
    });
    expect(out.kind).toBe("mfa_required");
  });

  it("throws on an unrecognisable body rather than guessing", () => {
    expect(() => parseLoginResponse({ something: "else" })).toThrow();
    expect(() => parseLoginResponse(null)).toThrow();
  });

  it("does not treat a false flag as a step-up", () => {
    expect(parseLoginResponse({ data: { uid: "u1", email: "a@b.test", tenant_id: "t1", mfa_required: false } }).kind)
      .toBe("complete");
  });

  it("throws when totp_required is true but session_id is missing", () => {
    expect(() => parseLoginResponse({ totp_required: true, session_token: "tok" })).toThrow();
  });

  it("throws when totp_required is true but session_token is missing", () => {
    expect(() => parseLoginResponse({ totp_required: true, session_id: "s1" })).toThrow();
  });

  it("throws when totp_required is true but session_id is empty string", () => {
    expect(() => parseLoginResponse({ totp_required: true, session_id: "", session_token: "tok" })).toThrow();
  });

  it("throws when totp_required is true but session_token is empty string", () => {
    expect(() => parseLoginResponse({ totp_required: true, session_id: "s1", session_token: "" })).toThrow();
  });

  it("honours totp_required at the top level even with uid/tenant_id present (flags at either level)", () => {
    // Regression: a nesting change must not silently complete a login with a factor outstanding.
    const out = parseLoginResponse({
      uid: "u1",
      tenant_id: "t1",
      email: "a@b.test",
      totp_required: true,
      session_id: "s1",
      session_token: "tok",
    });
    expect(out.kind).toBe("totp_required");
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
    // Regression: a nesting change must not silently complete a login with a factor outstanding.
    const out = parseLoginResponse({
      uid: "u1",
      tenant_id: "t1",
      email: "a@b.test",
      email_otp_required: true,
    });
    expect(out.kind).toBe("email_otp_required");
  });

  it("reads totp_required from inside data with session values there", () => {
    expect(
      parseLoginResponse({
        data: { uid: "u1", tenant_id: "t1", email: "a@b.test", totp_required: true, session_id: "s1", session_token: "tok" },
      })
    ).toEqual({ kind: "totp_required", sessionId: "s1", sessionToken: "tok" });
  });

  it("reads mfa_required from the top level", () => {
    expect(parseLoginResponse({ uid: "u1", tenant_id: "t1", email: "a@b.test", mfa_required: true })).toEqual({
      kind: "mfa_required",
    });
  });

  it("reads email_otp_required from the top level", () => {
    expect(parseLoginResponse({ uid: "u1", tenant_id: "t1", email: "a@b.test", email_otp_required: true })).toEqual({
      kind: "email_otp_required",
    });
  });

  it("does not treat a false flag at the top level as a step-up", () => {
    expect(parseLoginResponse({ uid: "u1", tenant_id: "t1", email: "a@b.test", mfa_required: false }).kind).toBe("complete");
  });

  it("reads handoff_url from inside data", () => {
    expect(parseLoginResponse({ data: { handoff_url: "https://auth.tesserix.app/ui/v2/login", auth_request_id: "V2_1" } }))
      .toEqual({ kind: "handoff", handoffUrl: "https://auth.tesserix.app/ui/v2/login" });
  });

  describe("a real completed Zitadel sign-in — callback_url alone, no uid/tenant_id", () => {
    // This is the EXACT body services/auth-bff/internal/zitadellogin/handler.go's
    // finishComplete sends on a genuine completed sign-in (password OR Google):
    // `writeJSON(w, 200, map[string]any{"callback_url": res.CallbackURL})`, pinned
    // server-side by handler_test.go's TestLoginCompleteCallsCompleteAndReturnsCallbackURL.
    // An earlier version of this function required uid/tenantId to recognise
    // "complete" and threw on this exact shape — every real Zitadel completion
    // (password or Google) fell through to a generic error. Nothing in this app
    // reads uid/email/tenantId off a "complete" outcome (every caller carries its
    // own server-resolved tenantId separately — see app/login/actions.ts), so
    // those fields are optional and their absence must not be an error.

    it("parses as complete with only a callbackUrl", () => {
      const out = parseLoginResponse({
        callback_url: "https://admin.mark8ly.com/auth/callback?code=c&state=s",
      });
      expect(out).toEqual({
        kind: "complete",
        callbackUrl: "https://admin.mark8ly.com/auth/callback?code=c&state=s",
      });
    });

    it("still lets a step-up win over a body that also carries callback_url", () => {
      expect(
        parseLoginResponse({
          callback_url: "https://admin.mark8ly.com/auth/callback?code=c",
          mfa_required: true,
        }).kind,
      ).toBe("mfa_required");

      expect(
        parseLoginResponse({
          callback_url: "https://admin.mark8ly.com/auth/callback?code=c",
          email_otp_required: true,
        }).kind,
      ).toBe("email_otp_required");

      expect(
        parseLoginResponse({
          callback_url: "https://admin.mark8ly.com/auth/callback?code=c",
          totp_required: true,
          session_id: "s1",
          session_token: "tok",
        }).kind,
      ).toBe("totp_required");
    });

    it("still throws when a body carries neither a step-up, an identity, nor a callback_url", () => {
      expect(() => parseLoginResponse({})).toThrow();
      expect(() => parseLoginResponse({ something: "else" })).toThrow();
    });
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
