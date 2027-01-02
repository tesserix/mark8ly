"use client";

import { useState, useTransition } from "react";
import { useSearchParams } from "next/navigation";

import { startSquareConnectAction } from "@/app/(admin)/settings/payments/actions";
import type { PaymentConfig } from "@/lib/api/settings-api";
import { ConnectionLine, ModeToggle, PanelFooter, PanelSection } from "./ConnectPanel";

const FAILED = "Square didn't connect. Try again, or contact us if it keeps failing.";
// Why the API refused a connection (passed back by the OAuth callback).
const REASONS: Record<string, string> = {
  location_unusable:
    "Your main Square location can't take card payments in this store's currency. Use a Square account set up in the store's country, with card payments turned on, and connect again.",
  account_in_use: "That Square account is already connected to another store.",
  invalid_state: "The Square link expired. Start again.",
};
// Square's own approval pages (production and sandbox).
const SQUARE_HOSTS = new Set(["https://connect.squareup.com", "https://connect.squareupsandbox.com"]);

/**
 * Connect with Square: the seller signs in to their Square account and
 * approves. No keys to copy; Mark8ly takes no fee.
 */
export function SquareConnectPanel({ config }: { config?: PaymentConfig }) {
  const params = useSearchParams();
  const outcome = params.get("square");
  const [error, setError] = useState<string | null>(
    outcome === "failed" ? (REASONS[params.get("reason") ?? ""] ?? FAILED) : null,
  );
  const [pending, startTransition] = useTransition();
  const connected = config?.connection === "connect" && config.is_active;
  // The seller removed Mark8ly in Square (the row stays, inactive).
  const revoked = config?.connection === "connect" && !config.is_active;

  const connect = () =>
    startTransition(async () => {
      setError(null);
      try {
        const res = await startSquareConnectAction();
        if (!res.ok) return setError(res.message);
        const url = new URL(res.url);
        if (!SQUARE_HOSTS.has(url.origin) || url.pathname !== "/oauth2/authorize") return setError(FAILED);
        window.location.assign(url.href);
      } catch {
        setError(FAILED);
      }
    });

  return (
    <div className="space-y-5">
      <PanelSection title="Account" hint="Your own Square account.">
        {connected ? (
          <div className="flex max-w-xl flex-wrap items-start justify-between gap-3 rounded-md border border-border-subtle bg-background-secondary px-3 py-2.5">
            <div>
              <p className="text-sm font-medium">Connected with Square</p>
              <code className="font-mono text-xs text-foreground-secondary">{config?.square_merchant_id}</code>
            </div>
            <a
              href={config?.mode === "live" ? "https://app.squareup.com/dashboard/" : "https://developer.squareup.com/console/en/sandbox-test-accounts"}
              target="_blank"
              rel="noopener noreferrer"
              className="text-sm underline underline-offset-4"
            >
              Open Square
            </a>
          </div>
        ) : (
          <>
            {revoked && <p className="text-sm">Mark8ly’s access was removed in Square. Reconnect to take payments again.</p>}
            <ol className="list-decimal space-y-1 pl-5 text-sm">
              <li>Click Continue to Square and sign in to your Square account.</li>
              <li>Approve access. You come back here when done. You won’t need to copy any keys.</li>
              <li>Payments go to your Square account’s main location, in its currency.</li>
            </ol>
          </>
        )}
        <ModeToggle value={config?.mode === "live" ? "live" : "test"} onChange={() => {}} disabled hint="Set by Mark8ly for your store." />
        <ConnectionLine>
          {connected ? (
            <span role="status">✓ Connected. Use Test connection on the card to check access.</span>
          ) : (
            "Checked when you come back from Square."
          )}
        </ConnectionLine>
      </PanelSection>
      <PanelSection title="At checkout" hint="What shoppers see.">
        <p className="text-sm">
          {connected
            ? "Shoppers pay by card, Apple Pay or Google Pay on Square’s secure page."
            : "Square shows at checkout after you connect."}
        </p>
      </PanelSection>
      {outcome === "connected" && connected && (
        <p role="status" className="text-sm text-[color:var(--moss-700)]">Square is connected.</p>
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
          label={pending ? "Opening Square…" : revoked ? "Reconnect Square" : "Continue to Square"}
          pending={pending}
          onSave={connect}
        />
      )}
    </div>
  );
}
