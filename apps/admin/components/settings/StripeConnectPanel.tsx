"use client";

import { useState, useTransition } from "react";
import { useRouter, useSearchParams } from "next/navigation";

import {
  disconnectStripeAction,
  startStripeConnectAction,
} from "@/app/(admin)/settings/payments/actions";
import type { PaymentConfig } from "@/lib/api/settings-api";

const FAILED = "Stripe didn't connect. Try again, or contact us if it keeps failing.";

/**
 * One-click Stripe: the seller signs in to their own Stripe account (or
 * creates one) and approves. No keys to copy; Mark8ly takes no fee.
 */
export function StripeConnectPanel({ config }: { config?: PaymentConfig }) {
  const router = useRouter();
  const outcome = useSearchParams().get("stripe");
  const [error, setError] = useState<string | null>(outcome === "failed" ? FAILED : null);
  const [pending, startTransition] = useTransition();
  const connected = config?.connection === "connect" && config.is_active;
  // The seller removed Mark8ly in their Stripe dashboard (the row stays, inactive).
  const revoked = config?.connection === "connect" && !config.is_active;

  const connect = () =>
    startTransition(async () => {
      setError(null);
      const res = await startStripeConnectAction();
      if (res.ok) window.location.assign(res.url);
      else setError(res.message);
    });

  const disconnect = () =>
    startTransition(async () => {
      setError(null);
      const res = await disconnectStripeAction();
      if (res.ok) router.refresh();
      else setError(res.message);
    });

  return (
    <div className="mb-6 space-y-3 rounded-md border border-[color:var(--ink-900)]/10 p-4">
      {connected ? (
        <>
          <p className="text-sm text-foreground">
            Connected with Stripe ({config?.mode === "live" ? "Live" : "Test"}). Payments go straight
            to your Stripe account:{" "}
            <code className="rounded bg-[color:var(--ink-900)]/5 px-1.5 py-0.5 font-mono text-xs">
              {config?.stripe_account_id}
            </code>
          </p>
          <button
            type="button"
            onClick={disconnect}
            disabled={pending}
            className="rounded-md border border-[color:var(--ink-900)]/15 px-4 py-2 text-sm font-medium text-foreground hover:bg-[color:var(--ink-900)]/5 disabled:opacity-50"
          >
            {pending ? "Disconnecting..." : "Disconnect Stripe"}
          </button>
        </>
      ) : (
        <>
          <p className="text-sm text-foreground-secondary">
            {revoked
              ? "Mark8ly's access was removed in Stripe, so checkout no longer offers Stripe. Reconnect to take payments again."
              : "Sign in to Stripe, or create an account there, and approve. No keys to copy. Payments go straight to your own Stripe account and Mark8ly takes no fee."}
          </p>
          <button
            type="button"
            onClick={connect}
            disabled={pending}
            className="rounded-md bg-[color:var(--ink-900)] px-5 py-2 text-sm font-medium text-white hover:bg-[color:var(--moss-700)] disabled:opacity-50"
          >
            {pending
              ? "Opening Stripe..."
              : revoked
                ? "Reconnect Stripe"
                : config
                  ? "Switch to one-click connection"
                  : "Connect with Stripe"}
          </button>
        </>
      )}
      {outcome === "connected" && connected && (
        <p role="status" className="text-sm text-[color:var(--moss-700)]">
          Stripe is connected.
        </p>
      )}
      {error && (
        <p role="alert" className="text-sm text-[color:var(--signal)]">
          {error}
        </p>
      )}
    </div>
  );
}
