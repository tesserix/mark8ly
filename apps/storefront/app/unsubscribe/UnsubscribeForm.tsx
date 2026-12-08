"use client";

import { useState, useTransition } from "react";
import { unsubscribe } from "./actions";

// A button, not an automatic opt-out on page load: mail scanners open links.
export function UnsubscribeForm({ token, storeName }: { token: string; storeName: string }) {
  const [state, setState] = useState<"idle" | "done" | "error">("idle");
  const [pending, start] = useTransition();

  if (state === "done") {
    return (
      <p role="status" className="text-base">
        You&apos;re unsubscribed. {storeName} won&apos;t send you marketing emails any more. Order
        emails still arrive.
      </p>
    );
  }
  return (
    <div className="space-y-4">
      <p className="text-base">Stop marketing emails from {storeName}?</p>
      <button
        type="button"
        disabled={pending || !token}
        onClick={() => start(async () => setState((await unsubscribe(token)).ok ? "done" : "error"))}
        className="rounded-md bg-[color:var(--storefront-text,var(--ink-900))] px-5 py-2.5 text-sm font-medium text-[color:var(--storefront-background,var(--paper-200))] disabled:opacity-50"
      >
        {pending ? "Unsubscribing…" : "Unsubscribe"}
      </button>
      {state === "error" && (
        <p role="alert" className="text-sm">
          That didn&apos;t work. Please try again in a moment.
        </p>
      )}
      {!token && <p className="text-sm">This link is incomplete. Use the link in the email.</p>}
    </div>
  );
}
