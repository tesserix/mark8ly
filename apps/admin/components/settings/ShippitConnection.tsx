"use client";

import { useEffect, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { useToast } from "@/components/feedback/Toaster";
import type { Warehouse } from "@/lib/api/warehouses-api";
import { ProviderCard, cardPrimaryBtn, useCloseCard } from "./ProviderCard";
import { ConnectionLine, ModeToggle, PanelFooter, PanelSection, ShipsFrom } from "./ConnectPanel";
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
  const closeCard = useCloseCard();
  const { toast } = useToast();
  const eligible = warehouses.filter(
    (wh) => wh.country_code?.toUpperCase() === "AU" && !wh.archived_at,
  );
  const [key, setKey] = useState("");
  const [warehouse, setWarehouse] = useState(
    eligible.length === 1 ? eligible[0]!.id : "",
  );
  const selected = eligible.find((wh) => wh.id === warehouse);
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
          toast.error("Shippit didn't connect. See the message above Save.");
          return;
        }
        setState(result.state);
        router.refresh();
        toast.success("Shippit connected");
        closeCard?.();
      } catch {
        // Usually a deploy swapped the server while this page was open.
        setError("Mark8ly was just updated. Refresh the page, then paste the key again.");
        toast.error("Shippit didn't connect. Refresh the page and try again.");
      }
    });
  }
  return (
    // One carrier pattern: the shared ProviderCard header; setup and the
    // connected view open in its panel (Set up / Edit), like ShipStation.
    <ProviderCard
      providerName="shippit"
      configured={verified}
      isActive={Boolean(enabled)}
      maskedKey=""
      mode="test"
      setupLabel="Set up"
      description={
        verified
          ? [
              existing?.warehouse_name || selected?.name,
              enabled ? "Rates and labels on" : "Fulfilment not enabled",
            ]
              .filter(Boolean)
              .join(" · ")
          : "Australian couriers. Staging only on dev."
      }
    >
      {verified ? (
        <div className="space-y-3 text-sm">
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
                      className={cardPrimaryBtn}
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
        <div className="space-y-4">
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
            <form
              onSubmit={submit}
              className="space-y-5 text-sm ph-no-capture"
              data-private="true"
              autoComplete="off"
            >
              <PanelSection title="Ships from" hint="Must match the pickup address in Shippit. One account per pickup location.">
                <ShipsFrom
                  id="shippit-warehouse"
                  warehouses={eligible}
                  value={warehouse}
                  onChange={setWarehouse}
                  disabled={pending}
                />
              </PanelSection>
              <PanelSection title="Account" hint="Your own Shippit account and key.">
                <ol className="list-decimal space-y-1 pl-5">
                  <li>
                    <a
                      className="underline"
                      href="https://app.staging.shippit.com/"
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      Open Shippit staging
                    </a>
                    , sign in and turn on an Australian carrier. Asked for Billing Settings?
                    Ask Shippit support for staging access; never enter a real card.
                  </li>
                  <li>Copy your key from Settings → Integrations → API keys.</li>
                </ol>
                <label className="block max-w-xl space-y-1.5">
                  <span className="block font-medium">API key</span>
                  <input
                    className="block w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 ph-no-capture"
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
                <p id="shippit-key-privacy" className="text-xs text-foreground-secondary">
                  Stored encrypted. Never share it in chat.
                </p>
                <ModeToggle value="test" onChange={() => {}} liveDisabled hint="Live is not available yet." />
                <ConnectionLine>Checked when you save.</ConnectionLine>
              </PanelSection>
              <PanelSection title="At checkout" hint="What shoppers see.">
                <p>Shippit rates show at checkout once the key is checked.</p>
              </PanelSection>
              {error && (
                <div role="alert" className="rounded-md border border-[color:var(--signal)]/30 bg-[color:var(--signal)]/[0.06] px-4 py-2.5 text-sm text-[color:var(--signal)]">
                  {error}
                </div>
              )}
              <PanelFooter
                label={pending ? "Verifying…" : "Save and connect"}
                pending={pending}
                disabled={!key.trim() || !selected}
              />
            </form>
          )}
        </div>
      )}
    </ProviderCard>
  );
}
