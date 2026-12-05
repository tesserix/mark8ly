import { afterEach, describe, expect, it } from "vitest";
import { handler, renderCustomMessage, type CustomMessageEvent } from "./cognito-custom-message";

const CODE = "{####}";

function event(triggerSource: string, clientMetadata?: Record<string, string>): CustomMessageEvent {
  return {
    triggerSource,
    request: { codeParameter: CODE, usernameParameter: null, clientMetadata },
    response: { emailSubject: null, emailMessage: null, smsMessage: null },
  };
}

function count(haystack: string, needle: string): number {
  return haystack.split(needle).length - 1;
}

const TRIGGERS = ["CustomMessage_ForgotPassword", "CustomMessage_SignUp", "CustomMessage_ResendCode"];

describe("renderCustomMessage", () => {
  for (const pool of ["sellers", "shoppers"] as const) {
    for (const trigger of TRIGGERS) {
      it(`${pool} ${trigger}: sets a subject and carries the code exactly once`, () => {
        const m = renderCustomMessage(pool, event(trigger));
        expect(m).not.toBeNull();
        expect(m!.subject.length).toBeGreaterThan(0);
        // Cognito rejects the message unless the placeholder is present.
        expect(count(m!.html, CODE)).toBe(1);
        expect(m!.html).toContain("mark8ly");
      });
    }
  }

  it("uses the seller copy", () => {
    expect(renderCustomMessage("sellers", event("CustomMessage_ForgotPassword"))!.subject).toBe(
      "Your mark8ly password reset code",
    );
    expect(renderCustomMessage("sellers", event("CustomMessage_SignUp"))!.subject).toBe(
      "Verify your email to finish setting up your store",
    );
  });

  it("names the shopper's store when the storefront passes it", () => {
    const m = renderCustomMessage("shoppers", event("CustomMessage_ForgotPassword", { store_name: "The Bondi Store" }));
    expect(m!.subject).toBe("Reset your password for The Bondi Store");
    expect(m!.html).toContain("The Bondi Store");
  });

  it("falls back to generic mark8ly copy without a store name", () => {
    const m = renderCustomMessage("shoppers", event("CustomMessage_ForgotPassword"));
    expect(m!.subject).toBe("Your mark8ly password reset code");
  });

  it("escapes the store name in the HTML", () => {
    const m = renderCustomMessage(
      "shoppers",
      event("CustomMessage_SignUp", { store_name: `<script>alert("x")</script> & Co` }),
    );
    expect(m!.html).not.toContain("<script>");
    expect(m!.html).toContain("&lt;script&gt;alert(&quot;x&quot;)&lt;/script&gt; &amp; Co");
    // A store name can never smuggle in a second code placeholder.
    const sneaky = renderCustomMessage("shoppers", event("CustomMessage_SignUp", { store_name: CODE }));
    expect(count(sneaky!.html, CODE)).toBe(1);
    expect(sneaky!.subject).not.toContain(CODE);
  });

  it("leaves other triggers alone", () => {
    expect(renderCustomMessage("sellers", event("CustomMessage_AdminCreateUser"))).toBeNull();
    expect(renderCustomMessage("shoppers", event("CustomMessage_Authentication"))).toBeNull();
  });
});

describe("handler", () => {
  afterEach(() => {
    delete process.env.COGNITO_POOL;
  });

  it("writes the rendered email into the response", async () => {
    process.env.COGNITO_POOL = "shoppers";
    const out = await handler(event("CustomMessage_ForgotPassword", { store_name: "Bondi" }));
    expect(out.response.emailSubject).toBe("Reset your password for Bondi");
    expect(count(out.response.emailMessage!, CODE)).toBe(1);
  });

  it("returns an unknown trigger untouched", async () => {
    process.env.COGNITO_POOL = "sellers";
    const e = event("CustomMessage_UpdateUserAttribute");
    const out = await handler(e);
    expect(out).toEqual(event("CustomMessage_UpdateUserAttribute"));
  });
});
