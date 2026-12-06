// Cognito CustomMessage trigger: replaces Cognito's plain-text code emails
// with mark8ly-branded HTML. Both pools use it; COGNITO_POOL says which.
// Cognito rejects the message unless request.codeParameter appears in it,
// so each email carries that placeholder exactly once.
//
// Kept free of imports so the Lambda bundle is just this file
// (infra/aws/functions/cognito-custom-message.ts re-exports the handler).

export interface CustomMessageEvent {
  triggerSource: string;
  request: {
    codeParameter: string;
    usernameParameter?: string | null;
    /** From the ClientMetadata of SignUp / ForgotPassword. */
    clientMetadata?: Record<string, string> | null;
  };
  response: {
    emailSubject?: string | null;
    emailMessage?: string | null;
    smsMessage?: string | null;
  };
}

export type Pool = "sellers" | "shoppers";

type Kind = "reset" | "verify";

const KIND: Record<string, Kind> = {
  CustomMessage_ForgotPassword: "reset",
  CustomMessage_SignUp: "verify",
  CustomMessage_ResendCode: "verify",
};

// Braces too, so a store name cannot add a second {####} placeholder.
const ENTITY: Record<string, string> = {
  "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;", "{": "&#123;", "}": "&#125;",
};

function escapeHtml(s: string): string {
  return s.replace(/[&<>"'{}]/g, (c) => ENTITY[c]!);
}

/** A store name fit for a subject line: one line, no placeholders, bounded. */
function cleanStoreName(raw: string | undefined): string {
  return (raw ?? "").replace(/[{}\p{Cc}]/gu, "").replace(/\s+/g, " ").trim().slice(0, 80);
}

interface Copy {
  subject: string;
  eyebrow: string;
  heading: string;
  body: string; // already HTML-safe
}

function copyFor(pool: Pool, kind: Kind, storeName: string): Copy {
  const store = storeName ? escapeHtml(storeName) : "";
  if (kind === "reset") {
    return {
      subject: pool === "shoppers" && storeName ? `Reset your password for ${storeName}` : "Your mark8ly password reset code",
      eyebrow: "Password reset",
      heading: "Reset your password",
      body: store
        ? `Enter this code on ${store} to choose a new password.`
        : "Enter this code where you asked to reset your password, then choose a new one.",
    };
  }
  if (pool === "sellers") {
    return {
      subject: "Verify your email to finish setting up your store",
      eyebrow: "Verify your email",
      heading: "Finish setting up your store",
      body: "Enter this code to verify your email and carry on setting up your mark8ly store.",
    };
  }
  return {
    subject: storeName ? `Verify your email for ${storeName}` : "Verify your email for mark8ly",
    eyebrow: "Verify your email",
    heading: "Confirm your email",
    body: store
      ? `Enter this code on ${store} to finish creating your account.`
      : "Enter this code to finish creating your account.",
  };
}

// House style: services/marketplace-api/internal/platform/notification/templates/login_otp.html
function layout(c: Copy, code: string): string {
  const serif = "Georgia,'Source Serif 4','Times New Roman',serif";
  return `<!DOCTYPE html>
<html lang="en"><head><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1.0"><title>${escapeHtml(c.heading)}</title></head>
<body style="margin:0;padding:0;background-color:#F7F6F2;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','Source Sans 3',Helvetica,Arial,sans-serif;color:#0E0E0C;">
<table width="100%" cellspacing="0" cellpadding="0" border="0" style="background-color:#F7F6F2;padding:48px 16px;"><tr><td align="center">
<table width="100%" cellspacing="0" cellpadding="0" border="0" style="max-width:560px;background-color:#FFFFFF;border:1px solid #ECEAE3;">
<tr><td style="padding:36px 40px 20px 40px;border-bottom:1px solid #ECEAE3;"><span style="font-family:${serif};font-size:22px;font-weight:500;letter-spacing:-0.025em;color:#0E0E0C;">mark8ly</span></td></tr>
<tr><td style="padding:40px 40px 24px 40px;">
<p style="margin:0 0 14px 0;font-size:11px;letter-spacing:0.16em;text-transform:uppercase;color:#7A766E;font-weight:600;">${c.eyebrow}</p>
<h1 style="margin:0 0 20px 0;font-family:${serif};font-size:36px;font-weight:500;letter-spacing:-0.025em;line-height:1.05;color:#0E0E0C;">${c.heading}</h1>
<p style="margin:0 0 32px 0;font-size:16px;line-height:1.7;color:#45433E;">${c.body}</p>
<table cellspacing="0" cellpadding="0" border="0" style="width:100%;margin:0 0 28px 0;"><tr><td align="center" style="padding:28px 0;background-color:#FAF9F5;border:1px solid #ECEAE3;"><span style="font-family:'SF Mono','Roboto Mono',Consolas,monospace;font-size:40px;font-weight:600;letter-spacing:0.24em;color:#0E0E0C;">${code}</span></td></tr></table>
</td></tr>
<tr><td style="padding:24px 40px 36px 40px;border-top:1px solid #ECEAE3;"><p style="margin:0;font-size:12px;line-height:1.7;color:#7A766E;">Didn&rsquo;t ask for this? You can ignore this email; nothing changes without the code.</p></td></tr>
</table>
<p style="margin:20px 0 0 0;font-size:11px;letter-spacing:0.16em;text-transform:uppercase;color:#A09C92;">Mark8ly &middot; A Tesserix product</p>
</td></tr></table>
</body></html>`;
}

/** The branded email for a trigger, or null to leave Cognito's default. */
export function renderCustomMessage(pool: Pool, event: CustomMessageEvent): { subject: string; html: string } | null {
  const kind = KIND[event.triggerSource];
  if (!kind) return null;
  const storeName = pool === "shoppers" ? cleanStoreName(event.request.clientMetadata?.store_name) : "";
  const copy = copyFor(pool, kind, storeName);
  return { subject: copy.subject, html: layout(copy, event.request.codeParameter) };
}

export async function handler(event: CustomMessageEvent): Promise<CustomMessageEvent> {
  const pool: Pool = process.env.COGNITO_POOL === "shoppers" ? "shoppers" : "sellers";
  const message = renderCustomMessage(pool, event);
  if (message) {
    event.response.emailSubject = message.subject;
    event.response.emailMessage = message.html;
  }
  return event;
}
