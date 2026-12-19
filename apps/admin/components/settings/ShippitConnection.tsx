"use client";

import { useEffect, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import type { Warehouse } from "@/lib/api/warehouses-api";
import type { ShippingConfig } from "@/lib/api/settings-api";
import {
  connectShippit,
  enableShippitTracking,
} from "@/app/(admin)/settings/shipping/shippit-actions";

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
  const [tracking, setTracking] = useState<"idle" | "configured" | "error">(
    "idle",
  );
  const [secure, setSecure] = useState(false);
  useEffect(() => setSecure(window.location.protocol === "https:"), []);
  const router = useRouter();
  const [step, setStep] = useState(1);
  const eligible = warehouses.filter(
    (wh) => wh.country_code?.toUpperCase() === "AU" && !wh.archived_at,
  );
  const [key, setKey] = useState("");
  const [warehouse, setWarehouse] = useState(
    eligible.length === 1 ? eligible[0]!.id : "",
  );
  const selected = eligible.find((wh) => wh.id === warehouse);
  function changeStep(next: number) {
    setKey("");
    setError(null);
    setStep(next);
  }
  const [error, setError] = useState<string | null>(null);
  const [state, setState] = useState<"verified" | "ready" | null>(null);
  const [pending, startTransition] = useTransition();
  const verified = Boolean(existing) || state !== null;
  const enabled = existing?.enabled || state === "ready";
  function submit(event: React.FormEvent) {
    event.preventDefault();
    if (
      pending ||
      !selected ||
      step !== 3 ||
      !available ||
      !editable ||
      verified
    )
      return;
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
        Test Australian delivery rates, labels and tracking with Shippit
        staging. Live keys and real deliveries are unavailable here.
      </p>
      {verified ? (
        <div className="rounded-md bg-background-secondary p-4 space-y-2 text-sm">
          {(existing?.warehouse_name || selected?.name) && (
            <p>
              Pickup warehouse · {existing?.warehouse_name || selected?.name}
            </p>
          )}
          {enabled ? (
            <>
              {editable && available && (
                <div className="space-y-2">
                  <p>
                    Receive tracking updates from Shippit. This adds one webhook
                    for this store and asks Shippit to omit delivery addresses
                    and receiver details. Existing webhooks are preserved.
                  </p>
                  {tracking === "configured" ? (
                    <p role="status">
                      Tracking webhook configured. Check a shipment in Orders to
                      confirm delivery of updates.
                    </p>
                  ) : (
                    <button
                      type="button"
                      className="rounded bg-foreground px-4 py-2 text-background disabled:opacity-50"
                      disabled={pending}
                      onClick={() =>
                        startTransition(async () => {
                          setTracking("idle");
                          try {
                            setTracking(
                              (await enableShippitTracking())
                                ? "configured"
                                : "error",
                            );
                          } catch {
                            setTracking("error");
                          }
                        })
                      }
                    >
                      {pending
                        ? "Checking tracking…"
                        : "Set up tracking updates"}
                    </button>
                  )}
                  {tracking === "error" && (
                    <p role="alert">
                      Could not confirm the webhook. Check Shippit permissions
                      and the six-webhook limit. You can still refresh tracking
                      from Orders.
                    </p>
                  )}
                </div>
              )}
              <h5 className="font-medium">Check your connection</h5>
              <ol className="list-decimal pl-5 space-y-1">
                <li>
                  Under Your delivery options, select ShipEngine and connected
                  couriers or Mark8ly couriers, whichever appears. Keep your
                  other delivery options configured.
                </li>
                <li>
                  Place a test order on your storefront with a physical product
                  and an Australian delivery address. Choose a Shippit staging
                  rate.
                </li>
                <li>
                  Open{" "}
                  <a href="/orders" className="underline">
                    Orders
                  </a>
                  , fulfil that order and compare its courier and tracking
                  number in{" "}
                  <a
                    className="underline"
                    href="https://app.staging.shippit.com/fulfilment/new_orders"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    Shippit staging
                  </a>
                  .
                </li>
                <li>
                  Compare the next tracking update in both dashboards. If the
                  status has not changed, refresh tracking in Orders and ask
                  Shippit support for a staging scan.
                </li>
              </ol>
              <p>
                If no quote appears, check carrier coverage, the pickup address
                and your parcel weight.
              </p>
            </>
          ) : (
            <p>
              Your pickup address was verified. Checkout rates and fulfilment
              are disabled for this connection.
            </p>
          )}
        </div>
      ) : (
        <details
          className="space-y-4"
          onToggle={(event) => {
            if (!event.currentTarget.open) changeStep(1);
          }}
        >
          <summary className="cursor-pointer font-medium focus-visible:outline-2">
            Set up Shippit
          </summary>
          {!editable ? (
            <p>Only the store owner or an admin can connect Shippit.</p>
          ) : !available ? (
            <p>Staging setup is unavailable for this store.</p>
          ) : !secure ? (
            <p>Open Mark8ly over HTTPS before entering a key.</p>
          ) : !eligible.length ? (
            <p>
              <a className="underline" href="#warehouses">
                Add an Australian warehouse
              </a>{" "}
              before connecting Shippit.
            </p>
          ) : (
            <div className="space-y-4 text-sm">
              <p role="status" className="font-medium">
                Step {step} of 3 ·{" "}
                {step === 1
                  ? "Prepare your account"
                  : step === 2
                    ? "Match your pickup address"
                    : "Connect your staging key"}
              </p>
              {step === 1 && (
                <>
                  <ol className="list-decimal space-y-2 pl-5">
                    <li>
                      <a
                        className="underline"
                        href="https://app.staging.shippit.com/"
                        target="_blank"
                        rel="noopener noreferrer"
                      >
                        Open Shippit staging
                      </a>{" "}
                      and sign in to this store’s own merchant account. Use one
                      Shippit account and key per pickup location.
                    </li>
                    <li>
                      Activate the account, confirm the pickup address and
                      enable an Australian domestic carrier.
                    </li>
                    <li>
                      Check Settings → Integrations → API keys. If you see
                      Billing Settings, ask Shippit support for staging access
                      or approved test payment details. Keep live card details
                      out of staging. Return to API keys after verification.
                    </li>
                  </ol>
                  <p>
                    <a
                      className="underline"
                      href="https://developer.shippit.com/dev_guide/using_apis/authentication.html"
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      Shippit API key guide
                    </a>
                  </p>
                  <button
                    type="button"
                    className="rounded bg-foreground px-4 py-2 text-background"
                    onClick={() => changeStep(2)}
                  >
                    Choose pickup location
                  </button>
                </>
              )}
              {step === 2 && (
                <>
                  <label className="block">
                    Pickup warehouse
                    <select
                      className="mt-1 block w-full rounded border p-2"
                      value={warehouse}
                      onChange={(e) => setWarehouse(e.target.value)}
                    >
                      <option value="">Choose a warehouse</option>
                      {eligible.map((wh) => (
                        <option key={wh.id} value={wh.id}>
                          {wh.name}
                        </option>
                      ))}
                    </select>
                  </label>
                  {selected && (
                    <p
                      className="rounded bg-background-secondary p-3 ph-no-capture"
                      data-private="true"
                    >
                      {[
                        selected.line1,
                        selected.line2,
                        selected.city,
                        selected.region,
                        selected.postal_code,
                        selected.country_code,
                      ]
                        .filter(Boolean)
                        .join(", ")}
                    </p>
                  )}
                  <p>
                    Check that this matches your Shippit pickup address,
                    including the suburb, state and postcode.{" "}
                    <a className="underline" href="#warehouses">
                      Review warehouses
                    </a>
                  </p>
                  <div className="flex gap-4">
                    <button type="button" onClick={() => changeStep(1)}>
                      Back
                    </button>
                    <button
                      type="button"
                      disabled={!selected}
                      className="rounded bg-foreground px-4 py-2 text-background disabled:opacity-50"
                      onClick={() => changeStep(3)}
                    >
                      Continue to API key
                    </button>
                  </div>
                </>
              )}
              {step === 3 && (
                <form
                  onSubmit={submit}
                  className="space-y-4 ph-no-capture"
                  data-private="true"
                  autoComplete="off"
                >
                  <p>
                    In{" "}
                    <a
                      className="underline"
                      href="https://app.staging.shippit.com/"
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      Shippit staging
                    </a>
                    , open Settings → Integrations → API keys. Copy the staging
                    key for {selected?.name} into the field below and select
                    Verify and connect.
                  </p>
                  <p>
                    Skip App integrations. The Klaviyo field is for marketing
                    events. Mark8ly connects directly to the Shippit API and
                    does not need a Shippit Connect app or CSV import.
                  </p>
                  <p>
                    Mark8ly will verify your pickup address and enable staging
                    rates and fulfilment for this store. Connecting does not
                    book a shipment.
                  </p>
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
                    Sent over HTTPS and stored encrypted. Do not share the key
                    in chat or support messages.
                  </p>
                  {error && (
                    <p role="alert" className="text-sm">
                      {error}
                    </p>
                  )}
                  <button
                    type="button"
                    className="mr-4"
                    disabled={pending}
                    onClick={() => changeStep(2)}
                  >
                    Back
                  </button>
                  <button
                    className="rounded bg-foreground px-4 py-2 text-background disabled:opacity-50"
                    type="submit"
                    disabled={pending || !key.trim() || !selected}
                  >
                    {pending ? "Verifying…" : "Verify and connect"}
                  </button>
                </form>
              )}
            </div>
          )}
        </details>
      )}
    </article>
  );
}
