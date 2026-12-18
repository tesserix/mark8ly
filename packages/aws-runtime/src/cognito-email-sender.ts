// Cognito CustomEmailSender trigger: Cognito hands over an encrypted code and
// we send the branded email through SES (the function's role), with Resend as
// the fallback when SES refuses. Copy and layout come from cognito-custom-message.
//
// Env: COGNITO_POOL, KMS_KEY_ARN, EMAIL_FROM, RESEND_API_KEY (via SSM_ENV),
// EMAIL_RECIPIENT_ALLOWLIST (development only: it carries a copy of prod data).

import { KmsKeyringNode, buildClient, CommitmentPolicy } from "@aws-crypto/client-node";
import { AwsClient } from "aws4fetch";

import { renderCustomMessage, type Pool } from "./cognito-custom-message";
import { loadSsmEnv } from "./ssm-env";

export interface CustomEmailSenderEvent {
  triggerSource: string;
  request: {
    code?: string | null;
    userAttributes: Record<string, string>;
    clientMetadata?: Record<string, string> | null;
  };
}

const SOURCE: Record<string, string> = {
  CustomEmailSender_ForgotPassword: "CustomMessage_ForgotPassword",
  CustomEmailSender_SignUp: "CustomMessage_SignUp",
  CustomEmailSender_ResendCode: "CustomMessage_ResendCode",
};

export function allowed(to: string, raw: string | undefined): boolean {
  const list = (raw ?? "").split(",").map((s) => s.trim().toLowerCase()).filter(Boolean);
  return list.length === 0 || list.includes(to.trim().toLowerCase());
}

/** Subject and HTML for a trigger, or null when there is nothing to send. */
export function renderEmail(pool: Pool, event: CustomEmailSenderEvent, code: string) {
  const source = SOURCE[event.triggerSource];
  if (!source) return null;
  return renderCustomMessage(pool, {
    triggerSource: source,
    request: { codeParameter: code, clientMetadata: event.request.clientMetadata },
    response: {},
  });
}

const { decrypt } = buildClient(CommitmentPolicy.REQUIRE_ENCRYPT_ALLOW_DECRYPT);

export async function handler(event: CustomEmailSenderEvent): Promise<void> {
  const pool: Pool = process.env.COGNITO_POOL === "shoppers" ? "shoppers" : "sellers";
  const to = event.request.userAttributes.email;
  if (!to || !event.request.code || !SOURCE[event.triggerSource]) return;
  if (!allowed(to, process.env.EMAIL_RECIPIENT_ALLOWLIST)) {
    console.log("cognito-email-sender: dropped, recipient not on allowlist", event.triggerSource);
    return;
  }
  await loadSsmEnv();
  const keyring = new KmsKeyringNode({ keyIds: [process.env.KMS_KEY_ARN!] });
  const { plaintext } = await decrypt(keyring, Buffer.from(event.request.code, "base64"));
  const msg = renderEmail(pool, event, plaintext.toString("utf8"));
  if (!msg) return;
  await deliver({ to, subject: msg.subject, html: msg.html });
}

/** Sends through SES, then Resend if SES fails. Throws when both fail. */
export async function deliver(mail: { to: string; subject: string; html: string }): Promise<void> {
  const from = `Mark8ly <${process.env.EMAIL_FROM}>`;
  const region = process.env.AWS_REGION;
  // Credentials rotate with the Lambda's role, so read them per send.
  const aws = new AwsClient({
    accessKeyId: process.env.AWS_ACCESS_KEY_ID ?? "",
    secretAccessKey: process.env.AWS_SECRET_ACCESS_KEY ?? "",
    sessionToken: process.env.AWS_SESSION_TOKEN,
    service: "ses",
    region,
    retries: 0, // the fallback is the retry
  });
  let sesError: unknown;
  try {
    const res = await aws.fetch(`https://email.${region}.amazonaws.com/v2/email/outbound-emails`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        FromEmailAddress: from,
        Destination: { ToAddresses: [mail.to] },
        Content: {
          Simple: {
            Subject: { Data: mail.subject, Charset: "UTF-8" },
            Body: { Html: { Data: mail.html, Charset: "UTF-8" } },
          },
        },
      }),
      signal: AbortSignal.timeout(5000),
    });
    if (res.ok) return;
    sesError = `ses ${res.status}`;
  } catch (err) {
    sesError = err;
  }
  console.warn("cognito-email-sender: ses failed, trying resend", String(sesError));
  const res = await fetch("https://api.resend.com/emails", {
    method: "POST",
    headers: { Authorization: `Bearer ${process.env.RESEND_API_KEY}`, "Content-Type": "application/json" },
    body: JSON.stringify({ from, to: [mail.to], subject: mail.subject, html: mail.html }),
    signal: AbortSignal.timeout(8000),
  });
  // Throwing makes Cognito report the failure to the caller instead of a silent no-email.
  if (!res.ok) throw new Error(`cognito-email-sender: resend ${res.status}`);
}
