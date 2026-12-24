"use client";

// ShippingSettingsClient — guided first-time setup (Ships from → Couriers → Connect), then a
// short summary with Edit buttons. Courier cards come from the country's supported carriers,
// plus "Your own courier" (manual prices, tracking added per order).

import { Fragment, useEffect, useState, type ReactNode } from "react";
import { ShipsFromChange } from "./ConnectPanel";
import { useRouter } from "next/navigation";
import { Check } from "lucide-react";

import type {
  ShippingConfig,
  SupportedProviders,
} from "@/lib/api/settings-api";
import type { Warehouse } from "@/lib/api/warehouses-api";
import { ShippitConnection } from "./ShippitConnection";
import { ProviderCard, cardPrimaryBtn, cardSecondaryBtn } from "./ProviderCard";
import { ShippingConfigForm } from "./ShippingConfigForm";
import type { DeliverySettings } from "@/lib/api/delivery-api";
import { OwnDeliverySettings } from "./OwnDeliverySettings";
import { readinessFor } from "@/lib/settings/shipping-readiness";
import { removeShippingConfig, saveShippingConfig } from "@/app/(admin)/settings/shipping/actions";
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

const primaryBtn = cardPrimaryBtn;
const secondaryBtn = cardSecondaryBtn;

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
  // Setup always starts at step 1, Ships from.
  const [step, setStep] = useState(0);
  const [chosen, setChosen] = useState<string[]>(() => courierIds.filter(isOn));

  // "#warehouses" (nav search, old /settings/warehouses links, "Add a warehouse") opens Ships from.
  useEffect(() => {
    const go = () => {
      if (window.location.hash === "#warehouses") {
        setStep(0);
        setMode("setup");
      }
    };
    go();
    window.addEventListener("hashchange", go);
    return () => window.removeEventListener("hashchange", go);
  }, []);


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
    // Closed and connected, every courier reads the same: where it ships from · which key · one fact.
    const carriers = cfg?.shipstation?.carriers;
    const connectedLine = cfg
      ? [
          cfg.warehouse_name ?? warehouses.find((w) => w.id === cfg.warehouse_id)?.name,
          cfg.api_key,
          !cfg.enabled
            ? "Rates hidden at checkout"
            : carriers !== undefined
              ? `${carriers === 1 ? "1 carrier" : `${carriers} carriers`} ready`
              : cfg.auto_schedule_pickup && carrier === "delhivery"
                ? "Pickups booked automatically"
                : undefined,
        ]
          .filter(Boolean)
          .join(" · ")
      : undefined;
    return (
      <ProviderCard
        key={carrier}
        providerName={carrier}
        isActive={cfg?.enabled ?? false}
        maskedKey=""
        mode={cfg?.mode ?? "test"}
        configured={configured}
        description={connectedLine || COURIERS[carrier]?.line}
        status={
          cfg && blockers.length > 0 ? (
            <StatusBadge tone="warning">Needs attention</StatusBadge>
          ) : cfg && !cfg.enabled ? (
            <>
              <StatusBadge tone="neutral">Paused</StatusBadge>
              <StatusBadge tone={cfg.mode === "live" ? "success" : "warning"}>
                {cfg.mode === "live" ? "Live mode" : "Test mode"}
              </StatusBadge>
            </>
          ) : undefined
        }
        onTest={
          // Only ShipStation can check a saved key without saving anything.
          cfg && carrier === "shipengine" && editable
            ? async () => {
                const r = await saveShippingConfig(carrier, {
                  check_shipstation: true,
                  api_key: "",
                  mode: cfg.mode,
                  is_active: cfg.enabled,
                  handling_fee: parseFloat(cfg.handling_fee) || 0,
                  free_shipping_min: parseFloat(cfg.free_shipping_threshold) || 0,
                  warehouse_id: cfg.warehouse_id,
                });
                if (!r.ok) return { success: false, error: r.message };
                if (r.shipstation?.carriers === 0)
                  return { success: false, error: "no carriers ready in ShipStation. Turn one on, then test again" };
                return { success: true };
              }
            : undefined
        }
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
      return (
        <ProviderCard
          key={OWN}
          providerName="Your own courier"
          configured={enabledOptions > 0}
          isActive={enabledOptions > 0}
          maskedKey=""
          mode=""
          status={badge(OWN)}
          description={
            enabledOptions > 0 && delivery
              ? [
                  warehouses.map((w) => w.name).join(", "),
                  delivery.options.filter((o) => o.enabled).map((o) => o.name).join(", "),
                  delivery.couriers.length === 1 ? "1 courier" : delivery.couriers.length > 1 ? `${delivery.couriers.length} couriers` : "",
                ]
                  .filter(Boolean)
                  .join(" · ")
              : COURIERS[OWN]!.line
          }
        >
          {delivery ? (
            <OwnDeliverySettings settings={delivery} editable={editable} hasActiveCourier={activeCourier} warehouses={warehouses} />
          ) : (
            <p role="alert">Delivery settings could not be loaded. Refresh the page.</p>
          )}
        </ProviderCard>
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
        <ShipsFromChange.Provider value={() => { setStep(0); window.scrollTo({ top: 0, behavior: "smooth" }); }}>
        <div>
          {chosen.map((id) => (
            // Every carrier is the same ProviderCard row (name + status, Set up / Edit, panel).
            <Fragment key={id}>{connectBody(id)}</Fragment>
          ))}
        </div>
        </ShipsFromChange.Provider>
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
