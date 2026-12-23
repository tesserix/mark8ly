"use client";

// apps/storefront/components/NotifyMeForm.tsx
//
// "Get an email when it's back" (F59), shown beside the sold-out control
// for the variant the shopper is looking at.

import { useId, useState, type FormEvent } from "react";
import { userMessage } from "@repo/ui/user-message";
import { useCustomerAuth } from "./CustomerAuthProvider";

const FALLBACK = "We couldn't save that. Please try again.";

export function NotifyMeForm({ handle, variantId }: { handle: string; variantId: string }) {
  const { email: signedInEmail } = useCustomerAuth();
  const id = useId();
  const [email, setEmail] = useState(signedInEmail ?? "");
  const [sending, setSending] = useState(false);
  const [done, setDone] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setSending(true);
    setError(null);
    try {
      const res = await fetch(`/api/products/${encodeURIComponent(handle)}/notify-me`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email: email.trim(), variant_id: variantId }),
      });
      if (res.ok) {
        setDone(email.trim());
      } else {
        const body = (await res.json().catch(() => null)) as { message?: string } | null;
        setError(userMessage(body?.message ?? "", FALLBACK));
      }
    } catch {
      setError(FALLBACK);
    } finally {
      setSending(false);
    }
  }

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-2">
      <label htmlFor={`${id}-email`} className="text-sm text-[color:var(--storefront-text,var(--ink-900))]">
        Get an email when it&apos;s back
      </label>
      <div className="flex flex-wrap gap-2">
        <input
          id={`${id}-email`}
          type="email"
          autoComplete="email"
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          aria-invalid={error ? true : undefined}
          aria-describedby={`${id}-status`}
          className="min-w-0 flex-1 rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/15 bg-[color:var(--storefront-surface)] px-3 py-2 text-sm text-[color:var(--storefront-text,var(--ink-900))] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
        />
        <button
          type="submit"
          disabled={sending}
          className="inline-flex items-center rounded-md bg-[color:var(--storefront-accent,var(--ink-900))] px-5 py-2 text-sm text-[color:var(--storefront-on-accent,var(--paper-200))] transition-opacity hover:opacity-90 disabled:opacity-60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
        >
          Notify me
        </button>
      </div>
      <p id={`${id}-status`} aria-live="polite" className="text-sm">
        {done && !error ? (
          <span className="text-[color:var(--storefront-text,var(--ink-900))]">
            We&apos;ll email you at {done} when it&apos;s back.
          </span>
        ) : error ? (
          <span className="text-[color:var(--storefront-danger)]">{error}</span>
        ) : null}
      </p>
    </form>
  );
}
