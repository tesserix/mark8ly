import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { allowed, deliver, renderEmail } from "./cognito-email-sender";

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

describe("deliver", () => {
  const mail = { to: "a@example.com", subject: "Code", html: "<p>1</p>" };
  const calls: Request[] = [];
  let responses: number[] = [];

  beforeEach(() => {
    calls.length = 0;
    vi.stubEnv("AWS_REGION", "ap-south-1");
    vi.stubEnv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE");
    vi.stubEnv("AWS_SECRET_ACCESS_KEY", "fake-secret");
    vi.stubEnv("EMAIL_FROM", "noreply@example.com");
    vi.stubEnv("RESEND_API_KEY", "re_fake");
    vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
      calls.push(new Request(input, init));
      return new Response("{}", { status: responses.shift() ?? 200 });
    });
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  });

  it("sends through SES, signed, and not Resend when SES accepts", async () => {
    responses = [200];
    await deliver(mail);
    expect(calls).toHaveLength(1);
    expect(calls[0]!.url).toBe("https://email.ap-south-1.amazonaws.com/v2/email/outbound-emails");
    expect(calls[0]!.headers.get("authorization")).toContain("/ap-south-1/ses/aws4_request");
    const body = await calls[0]!.json();
    expect(body.FromEmailAddress).toBe("Mark8ly <noreply@example.com>");
    expect(body.Destination.ToAddresses).toEqual(["a@example.com"]);
    expect(body.Content.Simple.Body.Html.Data).toBe("<p>1</p>");
  });

  it("falls back to Resend once when SES fails", async () => {
    responses = [500, 200];
    await deliver(mail);
    expect(calls.map((c) => new URL(c.url).hostname)).toEqual(["email.ap-south-1.amazonaws.com", "api.resend.com"]);
    expect(calls[1]!.headers.get("authorization")).toBe("Bearer re_fake");
  });

  it("throws when both providers fail", async () => {
    responses = [400, 500];
    await expect(deliver(mail)).rejects.toThrow(/resend 500/);
  });
});
