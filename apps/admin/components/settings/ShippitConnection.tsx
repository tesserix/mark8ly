"use client";

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@tesserix/web";
import { useEffect, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import type { Warehouse } from "@/lib/api/warehouses-api";
import { StatusBadge } from "@/components/ui/StatusBadge";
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
    // Same layout as the other carriers (ProviderCard): a divided row, not a boxed card.
    <article
      aria-label="Shippit connection"
      className="space-y-3 border-b border-border-subtle py-5 last:border-b-0"
    >
      <div className="flex items-center gap-3">
        <h3 className="font-serif text-lg font-medium text-foreground">Shippit</h3>
        <StatusBadge tone={enabled ? "success" : verified ? "warning" : "neutral"}>
          <span role="status">
            {verified
              ? enabled
                ? "Connected · staging"
                : "Verified · fulfilment not enabled"
              : "Not connected"}
          </span>
        </StatusBadge>
      </div>
      <p className="text-sm text-foreground-secondary">
        Shippit staging: test rates, labels and tracking. No real deliveries.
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
                    Get tracking updates from Shippit (adds one webhook, without
                    customer addresses).
                  </p>
                  {tracking === "configured" ? (
                    <p role="status">
                      Tracking updates are on.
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
                  Under Your delivery options, select ShipStation and connected
                  couriers or Mark8ly couriers, whichever appears. Keep your
                  other delivery options configured.
                </li>
                <li>
                  Place a test order on your storefront with a physical product
                  and an Australian delivery address. Select the quoted courier and check the price.
                </li>
                <li>
                  Open{" "}
                  <a href="/orders" className="underline">
                    Orders
                  </a>
                  , create the shipping label and check the tracking number in{" "}
                  <a
                    className="underline"
                    href="https://app.staging.shippit.com/fulfilment/track_orders"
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
                      and sign in. One account per pickup location.
                    </li>
                    <li>
                      Confirm the pickup address and turn on an Australian carrier.
                    </li>
                    <li>
                      Find your key in Settings → Integrations → API keys.
                      Asked for Billing Settings? Ask Shippit support for
                      staging access; never enter a real card.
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
                  <div className="block space-y-1">
                    <span id="shippit-warehouse-label">Pickup warehouse</span>
                    <Select value={warehouse || undefined} onValueChange={setWarehouse}>
                      <SelectTrigger aria-labelledby="shippit-warehouse-label">
                        <SelectValue placeholder="Choose a warehouse" />
                      </SelectTrigger>
                      <SelectContent>
                        {eligible.map((wh) => (
                          <SelectItem key={wh.id} value={wh.id}>
                            {wh.name}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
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
                    Must match your Shippit pickup address.{" "}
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
                    , copy the API key for {selected?.name} from Settings →
                    Integrations → API keys.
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
                    Stored encrypted. Never share it in chat or support messages.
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
