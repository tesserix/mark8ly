"use client";

import { useState, useTransition } from "react";
import { useRouter, useSearchParams } from "next/navigation";

import {
  disconnectStripeAction,
  startStripeConnectAction,
  testPayment,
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

  const [ready, setReady] = useState(revoked || outcome === "failed");
  const [confirmed, setConfirmed] = useState(false);
  const [verified, setVerified] = useState(false);
  const switching = Boolean(config && config.connection !== "connect");
  const step = connected ? 3 : ready ? 2 : 1;

  const connect = () =>
    startTransition(async () => {
      setError(null);
      try {
        const res = await startStripeConnectAction();
        if (!res.ok) return setError(res.message);
        const url = new URL(res.url);
        if (url.origin !== "https://connect.stripe.com" || url.pathname !== "/oauth/authorize") {
          return setError(FAILED);
        }
        window.location.assign(url.href);
      } catch {
        setError(FAILED);
      }
    });

  const verify = () =>
    startTransition(async () => {
      setVerified(false);
      setError(null);
      try {
        const res = await testPayment("stripe");
        if (!res.ok) setError(res.message);
        else if (!res.success) setError(res.error || "Couldn’t verify access. Try again.");
        else setVerified(true);
      } catch {
        setError("Couldn’t verify access. Try again.");
      }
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
      <h3 aria-live="polite" className="text-sm font-medium">
        Step {step} of 3 · {connected ? "Verify your account" : ready ? "Connect your account" : "Get ready"}
      </h3>
      {connected ? (
        <>
          <p className="text-sm text-foreground">
            Connected with Stripe ({config?.mode === "live" ? "Live" : "Test"}). Payments go straight
            to your Stripe account:{" "}
            <code className="rounded bg-[color:var(--ink-900)]/5 px-1.5 py-0.5 font-mono text-xs">
              {config?.stripe_account_id}
            </code>
          </p>
          {verified ? (
            <p role="status" className="text-sm">
              Account access verified. Check your Stripe Dashboard for any outstanding payment or payout requirements.
            </p>
          ) : (
            <button type="button" onClick={verify} disabled={pending}
              className="mr-3 rounded-md bg-[color:var(--ink-900)] px-4 py-2 text-sm text-white disabled:opacity-50">
              Verify connection
            </button>
          )}
          <button
            type="button"
            onClick={disconnect}
            disabled={pending}
            className="rounded-md border border-[color:var(--ink-900)]/15 px-4 py-2 text-sm font-medium text-foreground hover:bg-[color:var(--ink-900)]/5 disabled:opacity-50"
          >
            Disconnect Stripe
          </button>
        </>
      ) : !ready ? (
        <>
          <p className="text-sm text-foreground-secondary">
            Have your Stripe sign-in ready. Creating an account? Stripe may ask for business details,
            proof of identity and a bank account for payouts. You won’t need to copy API keys.
          </p>
          <button type="button" onClick={() => setReady(true)}
            className="rounded-md bg-[color:var(--ink-900)] px-5 py-2 text-sm text-white">
            Continue
          </button>
        </>
      ) : (
        <>
          <p className="text-sm text-foreground-secondary">
            {revoked && "Mark8ly’s access was removed in Stripe. Reconnect to take payments again. "}
            Sign in or create an account on Stripe. Approve access there, then return here to verify the connection.
          </p>
          {switching && (
            <label className="flex items-start gap-2 text-sm">
              <input type="checkbox" checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />
              I understand that approving access will replace this store’s current {config?.mode} Stripe key setup.
            </label>
          )}
          <button type="button" disabled={pending} className="mr-4 text-sm underline"
            onClick={() => { setReady(false); setConfirmed(false); setError(null); }}>
            Back
          </button>
          <button type="button" onClick={connect} disabled={pending || (switching && !confirmed)}
            className="rounded-md bg-[color:var(--ink-900)] px-5 py-2 text-sm text-white disabled:opacity-50">
            {pending ? "Opening Stripe..." : revoked ? "Reconnect Stripe" : "Connect with Stripe"}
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
