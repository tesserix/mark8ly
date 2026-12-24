"use client";

// ShippingSettingsClient — guided first-time setup (Ships from → Couriers → Connect), then a
// short summary with Edit buttons. Courier cards come from the country's supported carriers,
// plus "Your own courier" (manual prices, tracking added per order).

import { useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { Check } from "lucide-react";

import type {
  ShippingConfig,
  SupportedProviders,
} from "@/lib/api/settings-api";
import type { Warehouse } from "@/lib/api/warehouses-api";
import { ShippitConnection } from "./ShippitConnection";
import { ProviderCard } from "./ProviderCard";
import { ShippingConfigForm } from "./ShippingConfigForm";
import type { DeliverySettings } from "@/lib/api/delivery-api";
import { OwnDeliverySettings } from "./OwnDeliverySettings";
import { readinessFor } from "@/lib/settings/shipping-readiness";
import { removeShippingConfig } from "@/app/(admin)/settings/shipping/actions";
import { StatusBadge, type StatusTone } from "@/components/ui/StatusBadge";

interface ShippingSettingsClientProps {
  supported: SupportedProviders;
  configs: ShippingConfig[];
  /** The store's live warehouses — the carrier picker's options (#177 PR 5d). */
  warehouses: Warehouse[];
  /** The warehouse editor, rendered by the page; shown in the Ships from step. */
  warehouseEditor?: ReactNode;
  editable: boolean;
  owner?: boolean;
  /** ISO 3166 alpha-2 country code from the active store's session context. */
  storeCountry: string;
  /** Own-delivery setup; null when it could not be loaded. */
  delivery?: DeliverySettings | null;
}

const OWN = "own";

const COURIERS: Record<string, { name: string; line: string }> = {
  delhivery: { name: "Delhivery", line: "Live rates, labels and tracking across India." },
  shippit: { name: "Shippit", line: "Australian couriers through your Shippit account." },
  shipengine: { name: "ShipStation", line: "Rates and labels from your ShipStation account." },
  easyship: { name: "Easyship", line: "Courier prices from your Easyship account." },
  [OWN]: { name: "Your own courier", line: "Any local courier. Set your prices; add tracking to each order." },
};

const courierName = (id: string) => COURIERS[id]?.name ?? id;

const STEPS = ["Ships from", "Couriers", "Connect"] as const;

const primaryBtn =
  "rounded-md bg-foreground px-4 py-2 text-sm font-medium text-background disabled:opacity-40";
const secondaryBtn =
  "rounded-md border border-border-subtle px-4 py-2 text-sm text-foreground hover:bg-background-secondary";

export function ShippingSettingsClient({
  supported,
  configs,
  warehouses,
  warehouseEditor = null,
  editable,
  storeCountry,
  delivery = null,
}: ShippingSettingsClientProps) {
  const router = useRouter();
  const configByCarrier = new Map(configs.map((c) => [c.provider, c]));
  const country = storeCountry.toUpperCase();

  // Carriers offered in this country, then any connected carrier no longer offered, so it can
  // still be paused or removed. Shiprocket and platform connections are not offered.
  const offered = [
    ...(supported.shippit_manual_setup === true && country === "AU" ? ["shippit"] : []),
    ...supported.shipping_carriers.filter(
      (c) => c !== "shippit" && c !== "shiprocket" && !c.startsWith("mark8ly_"),
    ),
  ];
  const connectedElsewhere = configs
    .map((c) => c.provider)
    .filter((p) => !offered.includes(p) && p !== "shiprocket" && !p.startsWith("mark8ly_"));
  const carrierIds = [...new Set([...offered, ...connectedElsewhere])];
  const courierIds = delivery ? [...carrierIds, OWN] : carrierIds;

  const enabledOptions = delivery?.options.filter((o) => o.enabled).length ?? 0;
  const activeCourier = configs.some((c) => c.enabled && carrierIds.includes(c.provider));
  const isOn = (id: string) => (id === OWN ? enabledOptions > 0 : configByCarrier.has(id));
  const ready = warehouses.length > 0 && (activeCourier || enabledOptions > 0);

  const [mode, setMode] = useState<"setup" | "summary">(ready ? "summary" : "setup");
  const [step, setStep] = useState(warehouses.length > 0 ? 1 : 0);
  const [chosen, setChosen] = useState<string[]>(() => courierIds.filter(isOn));

  if (supported.manual_delivery || delivery?.manual_delivery) {
    return (
      <div className="space-y-6">
        <p className="text-sm text-foreground-secondary">
          Arrange delivery with your courier, then add tracking to each order.
        </p>
        {delivery ? (
          <OwnDeliverySettings settings={delivery} editable={editable} />
        ) : (
          <p role="alert">Delivery settings could not be loaded. Refresh the page.</p>
        )}
      </div>
    );
  }

  function statusFor(id: string): { label: string; tone: "on" | "off" | "warn" } {
    if (id === OWN) {
      return enabledOptions > 0
        ? { label: enabledOptions === 1 ? "1 option on" : `${enabledOptions} options on`, tone: "on" }
        : { label: "Off", tone: "off" };
    }
    const cfg = configByCarrier.get(id);
    if (!cfg) return { label: "Not connected", tone: "off" };
    if (!cfg.enabled) return { label: "Paused", tone: "warn" };
    return readinessFor(cfg, warehouses.length).length > 0
      ? { label: "Needs attention", tone: "warn" }
      : { label: "Connected", tone: "on" };
  }

  function carrierCard(carrier: string) {
    const cfg = configByCarrier.get(carrier);
    const configured = Boolean(cfg);
    const blockers = configured ? readinessFor(cfg, warehouses.length) : [];
    return (
      <ProviderCard
        key={carrier}
        providerName={carrier}
        isActive={cfg?.enabled ?? false}
        maskedKey={cfg?.api_key ?? ""}
        mode={cfg?.mode ?? "test"}
        configured={configured}
        onRemove={
          configured
            ? async () => {
                if (!editable) return;
                const result = await removeShippingConfig(carrier);
                if (!result.ok) return { ok: false, message: result.message };
                router.refresh();
                return { ok: true };
              }
            : undefined
        }
        banner={
          blockers.length > 0 ? (
            <ul role="status" className="mb-4 space-y-1 text-sm text-[color:var(--signal,#B7410E)]">
              {blockers.map((b) => (
                <li key={b.code}>{b.message}</li>
              ))}
            </ul>
          ) : null
        }
      >
        {editable ? (
          <ShippingConfigForm
            provider={carrier}
            easyshipMode={supported.easyship_mode}
            easyshipLivePilot={supported.easyship_live_pilot}
            existing={cfg}
            warehouses={warehouses}
          />
        ) : (
          <p className="text-sm text-foreground-tertiary">Ask a store owner or admin to connect this courier.</p>
        )}
      </ProviderCard>
    );
  }

  function connectBody(id: string): ReactNode {
    if (id === OWN) {
      return delivery ? (
        <OwnDeliverySettings settings={delivery} editable={editable} hasActiveCourier={activeCourier} />
      ) : (
        <p role="alert">Delivery settings could not be loaded. Refresh the page.</p>
      );
    }
    if (id === "shippit") {
      return (
        <ShippitConnection
          key={warehouses.map((wh) => wh.id).join(",")}
          warehouses={warehouses}
          editable={editable}
          available
          existing={configByCarrier.get("shippit")}
        />
      );
    }
    if (id === "easyship" && !configByCarrier.has("easyship")) {
      return editable ? (
        <ShippingConfigForm
          provider="easyship"
          easyshipMode={supported.easyship_mode}
          easyshipLivePilot={supported.easyship_live_pilot}
          warehouses={warehouses}
        />
      ) : (
        <p className="text-sm text-foreground-tertiary">Ask a store owner or admin to connect Easyship.</p>
      );
    }
    return carrierCard(id);
  }

  function open(at: number, only?: string[]) {
    if (only) setChosen(only);
    setStep(at);
    setMode("setup");
  }

  const toneOf = { on: "success", off: "neutral", warn: "warning" } as const satisfies Record<string, StatusTone>;
  const badge = (id: string) => {
    const s = statusFor(id);
    return (
      <StatusBadge tone={toneOf[s.tone]} className="shrink-0">
        {s.label}
      </StatusBadge>
    );
  };

  if (mode === "summary") {
    const inUse = courierIds.filter(isOn);
    return (
      <section aria-label="Shipping summary" className="divide-y divide-border-subtle rounded-lg border border-border-subtle">
        <div id="warehouses" className="flex flex-wrap items-center gap-3 px-4 py-3 scroll-mt-24">
          <div className="min-w-0 flex-1">
            <p className="font-medium text-foreground">Ships from</p>
            <p className="text-sm text-foreground-secondary">{warehouses.map((w) => w.name).join(", ")}</p>
          </div>
          {editable && (
            <button type="button" className={secondaryBtn} onClick={() => open(0)}>
              Edit
            </button>
          )}
        </div>
        {inUse.map((id) => (
          <div key={id} className="flex flex-wrap items-center gap-3 px-4 py-3">
            <div className="min-w-0 flex-1">
              <p className="font-medium text-foreground">{courierName(id)}</p>
              <p className="text-sm text-foreground-secondary">{COURIERS[id]?.line}</p>
            </div>
            {badge(id)}
            {editable && (
              <button type="button" className={secondaryBtn} onClick={() => open(2, [id])} aria-label={`Edit ${courierName(id)}`}>
                Edit
              </button>
            )}
          </div>
        ))}
        {editable && (
          <div className="px-4 py-3">
            <button type="button" className={secondaryBtn} onClick={() => open(1, inUse)}>
              Add or change couriers
            </button>
          </div>
        )}
      </section>
    );
  }

  const canNext = step === 0 ? warehouses.length > 0 : step === 1 ? chosen.length > 0 : true;

  return (
    <section aria-label="Shipping setup" className="space-y-6">
      <ol className="flex flex-wrap gap-2 text-sm" aria-label="Setup steps">
        {STEPS.map((label, i) => (
          <li
            key={label}
            aria-current={i === step ? "step" : undefined}
            className={`rounded-full border px-3 py-1 ${i === step ? "border-foreground text-foreground" : "border-border-subtle text-foreground-tertiary"}`}
          >
            {i + 1}. {label}
          </li>
        ))}
      </ol>

      {step === 0 && (
        <div id="warehouses" className="space-y-3 scroll-mt-24">
          <p className="text-sm text-foreground-secondary">Where do your orders leave from?</p>
          {warehouseEditor}
        </div>
      )}

      {step === 1 && (
        <div className="space-y-3">
          <p className="text-sm text-foreground-secondary">How will you deliver? Tick every option you use.</p>
          <div className="grid gap-3 sm:grid-cols-2">
            {courierIds.map((id) => {
              const on = chosen.includes(id);
              return (
                <button
                  key={id}
                  type="button"
                  aria-pressed={on}
                  disabled={!editable}
                  onClick={() => setChosen(on ? chosen.filter((c) => c !== id) : [...chosen, id])}
                  className={`flex flex-col items-start gap-1 rounded-lg border p-4 text-left ${on ? "border-foreground bg-background-secondary" : "border-border-subtle"}`}
                >
                  <span className="flex w-full items-center justify-between gap-2">
                    <span className="flex items-center gap-2 font-medium text-foreground">
                      <span aria-hidden className={`flex h-4 w-4 shrink-0 items-center justify-center rounded border ${on ? "border-foreground bg-foreground text-background" : "border-border-strong"}`}>
                        {on && <Check className="h-3 w-3" strokeWidth={3} />}
                      </span>
                      {courierName(id)}
                    </span>
                    {badge(id)}
                  </span>
                  <span className="text-sm text-foreground-secondary">{COURIERS[id]?.line}</span>
                </button>
              );
            })}
          </div>
          {courierIds.length === 0 && (
            <p role="alert">Delivery settings could not be loaded. Refresh the page.</p>
          )}
        </div>
      )}

      {step === 2 && (
        <div className="space-y-6">
          {chosen.map((id) => (
            // Every carrier is a divided row with a name + status header (ProviderCard and Shippit draw their own).
            <div key={id} className={(id === OWN || (id === "easyship" && !configByCarrier.has("easyship"))) ? "space-y-3 border-b border-border-subtle py-5 last:border-b-0" : undefined}>
              {(id === OWN || (id === "easyship" && !configByCarrier.has("easyship"))) && (
                <div className="flex items-center gap-3">
                  <h3 className="font-serif text-lg font-medium text-foreground">{courierName(id)}</h3>
                  {badge(id)}
                </div>
              )}
              {connectBody(id)}
            </div>
          ))}
        </div>
      )}

      <div className="flex flex-wrap items-center gap-3 border-t border-border-subtle pt-4">
        {step > 0 && (
          <button type="button" className={secondaryBtn} onClick={() => setStep(step - 1)}>
            Back
          </button>
        )}
        {step < 2 ? (
          <button type="button" className={primaryBtn} disabled={!canNext} onClick={() => setStep(step + 1)}>
            Next
          </button>
        ) : (
          <button type="button" className={primaryBtn} disabled={!ready} onClick={() => setMode("summary")}>
            Done
          </button>
        )}
        {step === 2 && !ready && (
          <p className="text-sm text-foreground-secondary">Connect a courier or turn on a delivery option to finish.</p>
        )}
      </div>
    </section>
  );
}
