"use client";

import { useEffect, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import type { Warehouse } from "@/lib/api/warehouses-api";
import type { ShippingConfig } from "@/lib/api/settings-api";
import { connectShippit } from "@/app/(admin)/settings/shipping/shippit-actions";

type Props = {
  warehouses: Warehouse[];
  editable: boolean;
  available: boolean;
  existing?: ShippingConfig;
};
export function ShippitConnection({
  warehouses,
  editable,
  available,
  existing,
}: Props) {
  const [secure, setSecure] = useState(false);
  useEffect(() => setSecure(window.location.protocol === "https:"), []);
  const router = useRouter();
  const [key, setKey] = useState("");
  const [warehouse, setWarehouse] = useState(
    warehouses.length === 1 ? warehouses[0]!.id : "",
  );
  const [error, setError] = useState<string | null>(null);
  const [state, setState] = useState<"verified" | "ready" | null>(null);
  const [pending, startTransition] = useTransition();
  const verified = Boolean(existing) || state !== null;
  const enabled = existing?.enabled || state === "ready";
  function submit(event: React.FormEvent) {
    event.preventDefault();
    if (!secure) {
      setKey("");
      setError("Open Mark8ly over HTTPS before entering a key.");
      return;
    }
    setError(null);
    const submittedKey = key;
    setKey("");
    startTransition(async () => {
      try {
        const result = await connectShippit({
          api_key: submittedKey,
          warehouse_id: warehouse,
        });
        if (!result.ok) {
          setError(result.message);
          return;
        }
        setState(result.state);
        router.refresh();
      } catch {
        setError(
          "Setup could not be confirmed. Refresh delivery settings before trying again.",
        );
      }
    });
  }
  return (
    <article
      aria-label="Shippit connection"
      className="rounded-lg border border-border-subtle p-5 space-y-3"
    >
      <h4 className="font-serif text-xl">Shippit</h4>
      <p role="status" className="text-sm">
        {verified
          ? enabled
            ? "Connected · staging"
            : "Verified · fulfilment not enabled"
          : "Not connected"}
      </p>
      <p className="text-sm text-foreground-secondary">
        Australian domestic delivery through your own Shippit account. Rates,
        labels, booking and tracking use your store’s connection when fulfilment
        is enabled. Shippit bills delivery charges to your account.
      </p>
      <p className="text-sm">
        Staging only. Live delivery is not available yet.
      </p>
      <details className="space-y-4">
        <summary className="cursor-pointer font-medium focus-visible:outline-2">
          Set up Shippit
        </summary>
        <ol className="list-decimal pl-5 space-y-2 text-sm">
          <li>
            <a
              className="underline"
              href="https://www.shippit.com/"
              target="_blank"
              rel="noopener noreferrer"
            >
              Create a Shippit account
            </a>
            . For development testing, use{" "}
            <a
              className="underline"
              href="https://app.staging.shippit.com/"
              target="_blank"
              rel="noopener noreferrer"
            >
              Shippit staging
            </a>
            . Complete activation, billing and carrier setup required by
            Shippit.
          </li>
          <li>
            Use one Shippit account and key per pickup location. Set its pickup
            address to exactly match the warehouse selected below.
          </li>
          <li>
            Open Shippit Settings → Integrations and obtain the API key. Follow
            the{" "}
            <a
              className="underline"
              href="https://developer.shippit.com/dev_guide/using_apis/authentication.html"
              target="_blank"
              rel="noopener noreferrer"
            >
              Shippit API key guide
            </a>
            .
          </li>
          <li>
            Enter the staging key here. Mark8ly verifies the pickup address and
            stores the key encrypted. The key is never shown again.
          </li>
        </ol>
        {verified ? (
          <p className="text-sm">
            {enabled
              ? "Create shipping labels from your orders and view tracking updates in Mark8ly."
              : "Your account and pickup address are verified. Shipment purchasing stays unavailable until fulfilment testing is approved."}{" "}
            {existing?.warehouse_name && `Pickup: ${existing.warehouse_name}.`}
          </p>
        ) : !editable ? (
          <p className="text-sm">Only the store owner can connect Shippit.</p>
        ) : !available ? (
          <p className="text-sm">
            Secure connection setup is being prepared. You can review the guide
            now.
          </p>
        ) : !secure ? (
          <p className="text-sm">
            Open Mark8ly over HTTPS before entering a key.
          </p>
        ) : warehouses.length === 0 ? (
          <p className="text-sm">
            Add a pickup location in{" "}
            <a className="underline" href="/settings/warehouses">
              Warehouses
            </a>{" "}
            before connecting.
          </p>
        ) : (
          <form
            onSubmit={submit}
            className="space-y-4 ph-no-capture"
            data-private="true"
            autoComplete="off"
          >
            <label className="block text-sm">
              Pickup warehouse
              <select
                className="block w-full rounded border p-2"
                value={warehouse}
                onChange={(e) => setWarehouse(e.target.value)}
                required
                disabled={pending}
              >
                <option value="">Choose a warehouse</option>
                {warehouses.map((wh) => (
                  <option key={wh.id} value={wh.id}>
                    {wh.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="block text-sm">
              Shippit staging API key
              <input
                className="block w-full rounded border p-2 ph-no-capture"
                data-private="true"
                type="password"
                value={key}
                onChange={(e) => setKey(e.target.value)}
                autoComplete="off"
                spellCheck={false}
                autoCapitalize="none"
                maxLength={4096}
                required
                disabled={pending}
                aria-describedby="shippit-key-privacy"
              />
            </label>
            <p
              id="shippit-key-privacy"
              className="text-xs text-foreground-secondary"
            >
              Sent over HTTPS and stored encrypted. Do not share the key in chat
              or support messages.
            </p>
            {error && (
              <p role="alert" className="text-sm">
                {error}
              </p>
            )}
            <button
              className="rounded bg-foreground px-4 py-2 text-background disabled:opacity-50"
              type="submit"
              disabled={pending || !key || !warehouse}
            >
              {pending ? "Verifying…" : "Verify and connect"}
            </button>
          </form>
        )}
      </details>
    </article>
  );
}
