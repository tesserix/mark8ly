"use client";

import { useState } from "react";
import { Check, Copy } from "lucide-react";

// The seller opens and verifies their own Razorpay account; PAN, bank and
// identity documents go to Razorpay, never to us. Razorpay's webhook API is
// partner-only, so step 5 gives the exact values to paste.
const WEBHOOK_EVENTS = ["payment.captured", "payment.failed", "refund.created"] as const;

/** part "account": steps 1–4 (Account section). part "webhook": step 5 (Webhook section). Default: all. */
export function RazorpayGuide({ webhookUrl, part }: { webhookUrl: string; part?: "account" | "webhook" }) {
  const account = part !== "webhook";
  const webhook = part !== "account";
  const [copied, setCopied] = useState(false);
  const copy = () => {
    navigator.clipboard.writeText(webhookUrl).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  };

  return (
    <ol className="space-y-4 text-sm text-foreground-secondary">
      {account && (<>
      <Step n={1} title="Create your Razorpay account">
        Sign up at{" "}
        <a
          href="https://razorpay.com/"
          target="_blank"
          rel="noopener noreferrer"
          className="font-medium text-foreground underline underline-offset-4"
        >
          razorpay.com
        </a>{" "}
        with your business email. You&rsquo;ll need your PAN and a bank account. These go to
        Razorpay, not to us.
      </Step>
      <Step n={2} title="Finish KYC in Razorpay">
        Razorpay checks your documents, usually within a few days. You can take test payments
        while you wait.
      </Step>
      <Step n={3} title="Switch to Live mode">
        In the Razorpay dashboard, use the Test/Live switch at the top. Live mode appears once KYC
        is approved.
      </Step>
      <Step n={4} title="Generate API keys">
        Go to Account &amp; Settings &rarr; API Keys &rarr; Generate Key. Copy the Key ID and Key
        Secret into the boxes below. Razorpay shows the secret only once.
      </Step>
      </>)}
      {webhook && (
      <Step n={5} title="Add the webhook">
        In Razorpay, go to Account &amp; Settings &rarr; Webhooks &rarr; Add New Webhook. Paste this
        URL, choose a secret, tick these events, then paste the same secret below.
        <div className="mt-2 flex items-center gap-2">
          <code className="flex-1 break-all rounded bg-[color:var(--ink-900)]/5 px-2 py-1 font-mono text-xs text-foreground">
            {webhookUrl}
          </code>
          <button
            type="button"
            onClick={copy}
            className="shrink-0 rounded p-1 text-foreground-secondary hover:text-foreground"
            aria-label="Copy webhook URL"
          >
            {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
          </button>
        </div>
        <ul className="mt-2 flex flex-wrap gap-2">
          {WEBHOOK_EVENTS.map((e) => (
            <li key={e}>
              <code className="rounded bg-[color:var(--ink-900)]/5 px-2 py-0.5 font-mono text-xs text-foreground">
                {e}
              </code>
            </li>
          ))}
        </ul>
      </Step>
      )}
    </ol>
  );
}

function Step({ n, title, children }: { n: number; title: string; children: React.ReactNode }) {
  return (
    <li className="flex gap-3">
      <span
        aria-hidden="true"
        className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[color:var(--ink-900)]/5 text-xs font-medium text-foreground"
      >
        {n}
      </span>
      <div>
        <h4 className="font-medium text-foreground">{title}</h4>
        <div className="mt-1 leading-relaxed">{children}</div>
      </div>
    </li>
  );
}
