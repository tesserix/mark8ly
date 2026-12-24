"use client";

// ShippingConfigForm — inline form for configuring a shipping carrier:
// Ships from → Account → At checkout, then Cancel · Save (see ConnectPanel).
//
// #177 PR 5d took the ADDRESS out of this form. It used to embed
// AddressFieldset and save a warehouse behind the carrier, keyed on the
// name the merchant typed — so a name that did not match exactly created a
// second, stockless warehouse instead of editing the first, and every order
// allocated to it was unshippable. A free-text field that must exactly
// match an existing record is the wrong contract. The merchant now picks
// from their real warehouses and the form sends an id.

import { useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useToast } from "@/components/feedback/Toaster";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@tesserix/web";
import { ToggleSwitch } from "./BrandingSettingsClient";
import { ConnectionLine, ModeToggle, PanelFooter, PanelSection, ShipsFrom } from "./ConnectPanel";
import { cardSecondaryBtn, useCloseCard } from "./ProviderCard";

import { saveShippingConfig } from "@/app/(admin)/settings/shipping/actions";
import type { ShippingConfig, StationReadiness } from "@/lib/api/settings-api";
import {
  defaultAutoSchedulePickup,
  supportsPickupAutomation,
} from "@/lib/settings/pickup-automation";
import { defaultCarrierActive } from "@/lib/settings/carrier-active";
import type { Warehouse } from "@/lib/api/warehouses-api";

interface ShippingConfigFormProps {
  provider: string;
  easyshipLivePilot?: boolean;
  easyshipMode?: "test" | "live";
  existing?: ShippingConfig;
  /** The store's live warehouses, for the picker. */
  warehouses: Warehouse[];
}

export function ShippingConfigForm({
  provider,
  easyshipMode,
  easyshipLivePilot,
  existing,
  warehouses,
}: ShippingConfigFormProps) {
  const router = useRouter();
  const { toast } = useToast();
  const closeCard = useCloseCard();
  const easyship = provider === "easyship";
  const pilot = easyship && easyshipLivePilot && easyshipMode === "test";
  const [apiKey, setApiKey] = useState("");
  const [secretKey, setSecretKey] = useState("");
  const [mode, setMode] = useState<"test" | "live">(
    (pilot ? existing?.mode : undefined) ?? (easyship ? easyshipMode : undefined) ?? (existing?.mode as "test" | "live") ?? "test",
  );
  const needsKey = !existing || (easyship && existing.mode !== mode);
  // New configs default ON: an inactive carrier quotes nothing and says
  // nothing. A saved choice always wins. See lib/settings/carrier-active.
  const [isActive, setIsActive] = useState(defaultCarrierActive(existing?.enabled));
  const [handlingFee, setHandlingFee] = useState(existing?.handling_fee ?? "0");
  const [freeShippingMin, setFreeShippingMin] = useState(
    existing?.free_shipping_threshold ?? "0",
  );
  // 500g is what checkout hardcoded before this was configurable, so an
  // untouched store keeps quoting exactly as it did.
  const [parcelWeight, setParcelWeight] = useState(
    String(existing?.default_parcel_weight_grams ?? 500),
  );

  // Pickup automation. A saved value always wins; the unset default is
  // ON only for carriers that actually implement SchedulePickup, so a
  // ShipEngine merchant is no longer shown a pre-ticked Delhivery
  // option. See lib/settings/pickup-automation.
  const showPickupAutomation = supportsPickupAutomation(provider);
  const [autoSchedulePickup, setAutoSchedulePickup] = useState(
    defaultAutoSchedulePickup(provider, existing?.auto_schedule_pickup),
  );
  const [defaultPickupSlotStart, setDefaultPickupSlotStart] = useState(
    existing?.default_pickup_slot_start ?? "14:00:00",
  );

  // Which warehouse this carrier ships from. With exactly one there is no
  // choice to make, so it binds silently and the card shows it read-only —
  // presenting a one-item dropdown would be asking a question with one
  // answer.
  const [warehouseId, setWarehouseId] = useState(
    existing?.warehouse_id ?? (warehouses.length === 1 ? warehouses[0]!.id : ""),
  );

  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState(false);
  const [pending, startTransition] = useTransition();

  const station = provider === "shipengine";
  const [publish, setPublish] = useState(false);
  const [readiness, setReadiness] = useState<StationReadiness>();

  function submit(checkOnly: boolean) {
    setReadiness(undefined);
    setError(null);
    setSuccess(false);

    // The phone rule that used to live here moved to the warehouse form
    // with the address — one rule, one place. Two validators for the same
    // requirement drift, and the one nobody remembers is the one that
    // stops matching.
    if (warehouses.length > 0 && !warehouseId) {
      setError("Choose which warehouse this carrier ships from.");
      return;
    }

    startTransition(async () => {
      const result = await saveShippingConfig(provider, {
        ...(station && {
          check_shipstation: checkOnly,
          publish_warehouse: !checkOnly && publish,
        }),
        api_key: apiKey,
        secret_key: secretKey || undefined,
        mode,
        is_active: isActive,
        handling_fee: parseFloat(handlingFee) || 0,
        free_shipping_min: parseFloat(freeShippingMin) || 0,
        // 0 or unparseable means "leave it alone" server-side, so a blank
        // box cannot silently reset a merchant's chosen weight.
        default_parcel_weight_grams: parseInt(parcelWeight, 10) || 0,
        // Only the id. The address is the warehouse's own; sending it from
        // here too would put one address behind two forms.
        warehouse_id: warehouseId || undefined,
        auto_schedule_pickup: autoSchedulePickup,
        default_pickup_slot_start: defaultPickupSlotStart,
        // Slot end mirrors the start + 4h — kept implicit because the UI
        // only offers the three named windows below, each with a fixed
        // 4-hour span. We send it anyway so the DB always has a value.
        default_pickup_slot_end: slotEndFor(defaultPickupSlotStart),
      });
      if (!result.ok) {
        setError(result.message);
        return;
      }
      setReadiness(result.shipstation);
      if (checkOnly) return;
      setPublish(false);
      setSuccess(true);
      setApiKey("");
      setSecretKey("");
      router.refresh();
      // Saving ends the task: say so and close; the card line shows the result.
      toast.success(`${name} saved`);
      closeCard?.();
    });
  }

  const inputClass =
    "w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 text-sm text-[color:var(--ink-900)] placeholder:text-[color:var(--ink-900)]/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] disabled:opacity-50";

  const name = provider === "shipengine" ? "ShipStation" : easyship ? "Easyship" : provider === "delhivery" ? "Delhivery" : provider.charAt(0).toUpperCase() + provider.slice(1);

  return (
    <form onSubmit={(e) => { e.preventDefault(); submit(false); }} className="space-y-5">
      <PanelSection
        title="Ships from"
        hint={station ? "Your ship-from and return address in ShipStation." : `Where ${name} collects your parcels.`}
      >
        <ShipsFrom
          id={`${provider}-warehouse`}
          warehouses={warehouses}
          value={warehouseId}
          disabled={pending}
          emptyText="A courier needs an origin address to quote a rate."
          onChange={(value) => {
            setReadiness(undefined); setPublish(false); setWarehouseId(value);
            setSuccess(false);
          }}
        />
        {station && (
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" checked={publish} disabled={pending || !warehouseId}
              onChange={(e) => setPublish(e.target.checked)} />
            Add this warehouse to ShipStation when I save
          </label>
        )}
      </PanelSection>

      <PanelSection title="Account" hint={`Your own ${name} account and key.`}>
        {station && (
          <ol className="list-decimal space-y-1 pl-5 text-sm">
            <li>
              In{" "}
              <a href="https://docs.shipstation.com/using-shipstation-carriers" target="_blank" rel="noopener noreferrer" className="underline">
                ShipStation
              </a>
              , turn on at least one carrier.
            </li>
            <li>Copy your API V2 key (test keys start with TEST_).</li>
          </ol>
        )}
        {provider === "delhivery" && (
          <ol className="list-decimal space-y-1 pl-5 text-sm">
            <li>Sign in to your Delhivery account and find your API token.</li>
            <li>Paste it below. Your Delhivery account manager can send it if you can't find it.</li>
          </ol>
        )}
        {pilot && (
          <div className="space-y-2 text-sm">
            <label className="flex items-center gap-2 font-medium">
              <input type="checkbox" checked={mode === "live"} disabled={pending}
                onChange={(event) => {
                  setMode(event.target.checked ? "live" : "test");
                  setApiKey("");
                  setSuccess(false);
                  setError(null);
                }} />
              Use live Easyship for New Demo Store
            </label>
            <p>Switching modes requires a separate token. Live rates use your API allowance.
              Exporting a paid test order shares its delivery details with your real Easyship account and creates an unpaid shipment. No postage is purchased.</p>
          </div>
        )}
        {easyship && (
          <div id="easyship-key-help" className="space-y-2 text-sm text-foreground-secondary">
            <p className="font-medium text-foreground">
              {mode === "test" ? "Test mode · Sample rates only" : "Live mode · Customers will see real rates"}
            </p>
            <ol className="list-decimal space-y-1 pl-5">
              <li>Open <a className="underline" target="_blank" rel="noopener noreferrer" href="https://app.easyship.com/api-connections">Easyship APIs &amp; Webhooks</a> and select or create a connection for this store.</li>
              <li>Under <strong>{mode === "test" ? "Sandbox" : "Production"}</strong>, enable Rates and shipment read and write access.</li>
              <li>Paste the token starting with <code>{mode === "test" ? "sand_" : "prod_"}</code>.</li>
            </ol>
            <p>Saving checks a sample rate. {mode === "live" && "This counts toward your API allowance. "}You buy postage in Easyship.</p>
            <Link className="inline-block underline" href="/support/help/easyship" target="_blank" rel="noopener noreferrer">
              Connect Easyship and test one order
            </Link>
          </div>
        )}
        <div className="grid max-w-xl gap-4 sm:grid-cols-2">
          <Field label={easyship ? (mode === "test" ? "Easyship sandbox token" : "Easyship production token") : "API key"} htmlFor={`${provider}-api-key`}>
            <input
              id={`${provider}-api-key`}
              type="password"
              autoComplete="off"
              value={apiKey}
              onChange={(e) => { setReadiness(undefined); setApiKey(e.target.value); setSuccess(false); }}
              placeholder={!needsKey ? "Enter new key to replace" : easyship ? (mode === "test" ? "sand_…" : "prod_…") : "API key"}
              required={needsKey}
              disabled={pending}
              aria-describedby={`${provider}-api-key-hint`}
              className={inputClass}
            />
            {/* A blank field keeps the stored key (see the shipping upsert action). */}
            <p id={`${provider}-api-key-hint`} className="text-xs text-foreground-secondary">
              {!needsKey && existing?.api_key ? (
                <>Saved key <span className="font-mono">{existing.api_key}</span>. Leave blank to keep it.</>
              ) : (
                "Stored encrypted. Never share it in chat."
              )}
            </p>
          </Field>
          {!station && !easyship && <Field label="Secret key" htmlFor={`${provider}-secret-key`}>
            <input
              id={`${provider}-secret-key`}
              type="password"
              autoComplete="off"
              value={secretKey}
              onChange={(e) => { setSecretKey(e.target.value); setSuccess(false); }}
              placeholder="Optional"
              disabled={pending}
              className={inputClass}
            />
          </Field>}
        </div>
        {!pilot && (
          <ModeToggle
            value={mode}
            disabled={pending || easyship}
            onChange={(value) => { setReadiness(undefined); setMode(value); setSuccess(false); }}
            hint={
              easyship
                ? "Set by Mark8ly for your store."
                : mode === "live"
                  ? station ? "Live labels use your postage balance." : "Live books real labels."
                  : undefined
            }
          />
        )}
        {station ? (
          <ConnectionLine>
            <button type="button" className={cardSecondaryBtn}
              disabled={pending || !warehouseId || (!apiKey.trim() && needsKey)}
              onClick={() => submit(true)}>
              Check connection
            </button>
            {readiness && (
              <div role="status" className="space-y-1 text-sm">
                <p>{readiness.carriers === 0
                  ? "✗ No carriers ready. In ShipStation, open Settings → Shipping Carriers and turn one on."
                  : `✓ Key works · ${readiness.carriers === 1 ? "1 carrier" : `${readiness.carriers} carriers`} ready`}</p>
                <p>{({
                  missing: "This warehouse is not in ShipStation yet.",
                  matched: "Your warehouse address is already in ShipStation.",
                  created: "Warehouse added to ShipStation.",
                  conflict: `ShipStation already has a warehouse called "${warehouses.find((w) => w.id === warehouseId)?.name ?? "this"}" at a different address. In ShipStation, open Settings → Ship From Locations and fix or rename it, then check again.`,
                })[readiness.warehouse]}</p>
              </div>
            )}
            {mode === "live" && (
              <p className="w-full text-xs">Live labels are paid from your ShipStation balance. Add funds in ShipStation before your first order.</p>
            )}
          </ConnectionLine>
        ) : (
          <ConnectionLine>
            {easyship
              ? "Checked when you save (one sample rate)."
              : "Checked when you create your first label. Try one in Test mode first."}
          </ConnectionLine>
        )}
      </PanelSection>

      {/* Only for carriers that implement SchedulePickup (Delhivery). */}
      {showPickupAutomation && (
        <PanelSection title="Pickups">
          <label className="flex items-center gap-2 cursor-pointer select-none text-sm">
            <input
              type="checkbox"
              checked={autoSchedulePickup}
              onChange={(e) => { setAutoSchedulePickup(e.target.checked); setSuccess(false); }}
              disabled={pending}
              className="h-4 w-4"
            />
            Book a Delhivery pickup when a label is created
          </label>
          <Field label="Pickup window" htmlFor={`${provider}-pickup-slot`}>
            <Select
              value={defaultPickupSlotStart}
              onValueChange={(value) => {
                setDefaultPickupSlotStart(value);
                setSuccess(false);
              }}
              disabled={pending || !autoSchedulePickup}
            >
              <SelectTrigger id={`${provider}-pickup-slot`} className="w-64">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="10:00:00">Morning (10:00 – 14:00)</SelectItem>
                <SelectItem value="14:00:00">Afternoon (14:00 – 18:00)</SelectItem>
                <SelectItem value="16:00:00">Evening (16:00 – 20:00)</SelectItem>
              </SelectContent>
            </Select>
            <p className="text-xs text-foreground-secondary mt-1">
              The next business day after the label is created.
            </p>
          </Field>
        </PanelSection>
      )}

      <PanelSection title="At checkout" hint="What shoppers see.">
        <div className="flex items-start gap-3">
          <ToggleSwitch
            label={`Show ${name} rates at checkout`}
            checked={isActive}
            onChange={(v) => { setIsActive(v); setSuccess(false); }}
            disabled={pending}
          />
          <div className="text-sm">
            <p className="font-medium">Show {name} rates at checkout</p>
            <p className="text-xs text-foreground-secondary">Turn off to pause without removing the key.</p>
          </div>
        </div>
        <details className="group">
          <summary className="cursor-pointer text-sm font-medium">
            Fees and default weight (optional)
          </summary>
          <div className="mt-4 grid max-w-xl gap-4 sm:grid-cols-2">
            <Field label="Handling fee" htmlFor={`${provider}-handling-fee`}>
              <input id={`${provider}-handling-fee`} type="number" step="0.01" min="0" value={handlingFee}
                onChange={(e) => { setHandlingFee(e.target.value); setSuccess(false); }}
                disabled={pending} className={inputClass} />
              <p className="text-xs text-foreground-secondary mt-1">Added to every shipment.</p>
            </Field>
            <Field label="Free shipping threshold" htmlFor={`${provider}-free-shipping`}>
              <input id={`${provider}-free-shipping`} type="number" step="0.01" min="0" value={freeShippingMin}
                onChange={(e) => { setFreeShippingMin(e.target.value); setSuccess(false); }}
                disabled={pending} className={inputClass} />
              <p className="text-xs text-foreground-secondary mt-1">Orders above this ship free. 0 turns it off.</p>
            </Field>
            <Field label="Default parcel weight (g)" htmlFor={`${provider}-parcel-weight`}>
              <input id={`${provider}-parcel-weight`} type="number" step="1" min="1" value={parcelWeight}
                onChange={(e) => { setParcelWeight(e.target.value); setSuccess(false); }}
                disabled={pending} className={inputClass} />
              <p className="text-xs text-foreground-secondary mt-1">Used when a product has no weight set.</p>
            </Field>
          </div>
        </details>
      </PanelSection>

      {error && (
        <div role="alert" className="rounded-md border border-[color:var(--signal)]/30 bg-[color:var(--signal)]/[0.06] px-4 py-2.5 text-sm text-[color:var(--signal)]">
          {error}
        </div>
      )}
      {success && (
        <div role="status" className="animate-in fade-in duration-300 rounded-md border border-[color:var(--moss-700)]/20 bg-[color:var(--moss-700)]/5 px-4 py-2.5 text-sm text-[color:var(--moss-700)]">
          {easyship
            ? isActive
              ? "Easyship connected. Enter a delivery address at checkout to check available rates."
              : "Easyship paused. Your token is saved and shoppers will no longer see these rates."
            : "Saved."}
        </div>
      )}

      <PanelFooter
        label={existing ? "Save" : "Save and connect"}
        pending={pending}
        disabled={((station || easyship) && warehouses.length === 0) || (!apiKey.trim() && needsKey)}
      />
    </form>
  );
}

// slotEndFor derives the slot-end string from the chosen start. We
// offer three fixed 4-hour windows so there's no free-form edit path
// — encoding the mapping here keeps the UI from surfacing a separate
// "Slot end" picker that would just confuse the merchant.
function slotEndFor(start: string): string {
  switch (start) {
    case "10:00:00":
      return "14:00:00";
    case "16:00:00":
      return "20:00:00";
    case "14:00:00":
    default:
      return "18:00:00";
  }
}

function Field({
  label,
  htmlFor,
  children,
}: {
  label: string;
  htmlFor: string;
  children: React.ReactNode;
}) {
  return (
    <div className="space-y-1.5">
      <label htmlFor={htmlFor} className="block text-sm font-medium text-[color:var(--ink-900)]">
        {label}
      </label>
      {children}
    </div>
  );
}
