"use client";

import { useState, useTransition, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";

import {
  startStripeConnectAction,
} from "@/app/(admin)/settings/payments/actions";
import type { PaymentConfig } from "@/lib/api/settings-api";
import { ConnectionLine, ModeToggle, PanelFooter, PanelSection } from "./ConnectPanel";

const FAILED = "Stripe didn't connect. Try again, or contact us if it keeps failing.";

/**
 * One-click Stripe: the seller signs in to their own Stripe account (or
 * creates one) and approves. No keys to copy; Mark8ly takes no fee.
 */
export function StripeConnectPanel({ config, advanced }: { config?: PaymentConfig; advanced?: ReactNode }) {
  const outcome = useSearchParams().get("stripe");
  const [error, setError] = useState<string | null>(outcome === "failed" ? FAILED : null);
  const [pending, startTransition] = useTransition();
  const connected = config?.connection === "connect" && config.is_active;
  // The seller removed Mark8ly in their Stripe dashboard (the row stays, inactive).
  const revoked = config?.connection === "connect" && !config.is_active;

  const [confirmed, setConfirmed] = useState(false);
  const switching = Boolean(config && config.connection !== "connect");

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

  return (
    <div className="space-y-5">
      <PanelSection title="Account" hint="Your own Stripe account.">
        {connected ? (
          <div className="flex max-w-xl flex-wrap items-start justify-between gap-3 rounded-md border border-border-subtle bg-background-secondary px-3 py-2.5">
            <div>
              <p className="text-sm font-medium">Connected with Stripe</p>
              <code className="font-mono text-xs text-foreground-secondary">{config?.stripe_account_id}</code>
            </div>
            <a href="https://dashboard.stripe.com/" target="_blank" rel="noopener noreferrer" className="text-sm underline underline-offset-4">
              Open Stripe
            </a>
          </div>
        ) : (
          <>
            {revoked && (
              <p className="text-sm">Mark8ly’s access was removed in Stripe. Reconnect to take payments again.</p>
            )}
            <ol className="list-decimal space-y-1 pl-5 text-sm">
              <li>Click Continue to Stripe and sign in, or create an account. You won’t need to copy API keys.</li>
              <li>Stripe may ask for business details, proof of identity and a bank account for payouts.</li>
              <li>Approve access. You come back here when done.</li>
            </ol>
            {switching && (
              <label className="flex items-start gap-2 text-sm">
                <input type="checkbox" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} />
                I understand that approving access will replace this store’s current {config?.mode} Stripe key setup.
              </label>
            )}
          </>
        )}
        <ModeToggle
          value={config?.mode === "live" ? "live" : "test"}
          onChange={() => {}}
          disabled
          hint="Set by Mark8ly for your store."
        />
        <ConnectionLine>
          {connected ? (
            <span role="status">✓ Connected. Use Test connection on the card to check access.</span>
          ) : (
            "Checked when you come back from Stripe."
          )}
        </ConnectionLine>
        {advanced}
      </PanelSection>
      <PanelSection title="At checkout" hint="What shoppers see.">
        <p className="text-sm">
          {connected ? "Shoppers can pay by card." : "Card payments show at checkout after you connect."}
        </p>
      </PanelSection>
      {outcome === "connected" && connected && (
        <p role="status" className="text-sm text-[color:var(--moss-700)]">Stripe is connected.</p>
      )}
      {error && (
        <p role="alert" className="text-sm text-[color:var(--signal)]">
          {error}
        </p>
      )}
      {connected ? (
        <PanelFooter />
      ) : (
        <PanelFooter
          label={pending ? "Opening Stripe…" : revoked ? "Reconnect Stripe" : "Continue to Stripe"}
          pending={pending}
          disabled={switching && !confirmed}
          onSave={connect}
        />
      )}
    </div>
  );
}
