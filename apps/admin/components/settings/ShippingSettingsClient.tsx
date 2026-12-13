"use client";

// ShippingSettingsClient — renders one configuration card per shipping
// carrier the store's country supports (read from supported_countries via
// the supported-providers API). Unconfigured carriers expose "Add
// credentials"; configured carriers expose Edit and Remove.

import { useRouter } from "next/navigation";

import type {
  ShippingConfig,
  SupportedProviders,
} from "@/lib/api/settings-api";
import type { Warehouse } from "@/lib/api/warehouses-api";
import { ProviderCard } from "./ProviderCard";
import { ShippingConfigForm } from "./ShippingConfigForm";
import type { DeliverySettings } from "@/lib/api/delivery-api";
import { ModeSwitch, OwnDeliverySettings } from "./OwnDeliverySettings";
import { readinessFor } from "@/lib/settings/shipping-readiness";
import { removeShippingConfig } from "@/app/(admin)/settings/shipping/actions";

interface ShippingSettingsClientProps {
  supported: SupportedProviders;
  configs: ShippingConfig[];
  /** The store's live warehouses — the carrier picker's options (#177 PR 5d). */
  warehouses: Warehouse[];
  editable: boolean;
  /**
   * ISO 3166 alpha-2 country code from the active store's session
   * context. Used to pre-select the warehouse country dropdown. We
   * trust this over `supported.country_code` because the session
   * context is the canonical source.
   */
  storeCountry: string;
  /** Own-delivery setup; null when it could not be loaded (carrier-only UI). */
  delivery?: DeliverySettings | null;
}

export function ShippingSettingsClient({
  supported,
  configs,
  warehouses,
  editable,
  storeCountry,
  delivery = null,
}: ShippingSettingsClientProps) {
  const router = useRouter();

  // Index existing configs by carrier so each supported carrier card can
  // look up its own state in O(1).
  const configByCarrier = new Map(configs.map((c) => [c.provider, c]));

  if (supported.manual_delivery || delivery?.manual_delivery) {
    return (
      <div className="space-y-6">
        <div>
          <h3 className="font-serif text-xl">Manual delivery</h3>
          <p className="text-sm text-foreground-secondary">
            Arrange delivery with your courier. Set your delivery prices and
            couriers here, then record shipment tracking on each order. Labels
            are created outside Mark8ly.
          </p>
        </div>
        {delivery ? (
          <OwnDeliverySettings settings={delivery} editable={editable} />
        ) : (
          <p role="alert">
            Delivery settings could not be loaded. Refresh the page before
            making changes.
          </p>
        )}
      </div>
    );
  }
  if (delivery?.mode === "own") {
    return (
      <div className="space-y-8">
        <ModeSwitch mode="own" editable={editable} />
        <OwnDeliverySettings settings={delivery} editable={editable} />
      </div>
    );
  }

  const modeSwitch = delivery && (
    <div className="pb-4">
      <ModeSwitch mode="carrier" editable={editable} />
    </div>
  );

  if (supported.shipping_carriers.length === 0) {
    return (
      <div>
        {modeSwitch}
        <p className="border-t border-border-subtle py-10 text-sm text-foreground-tertiary">
          No shipping carriers are currently available for{" "}
          {supported.country_name} ({supported.country_code}).
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {modeSwitch}
      {supported.shipping_carriers.map((carrier) => {
        const cfg = configByCarrier.get(carrier);
        const configured = Boolean(cfg);
        // Everything standing between this carrier and a live rate. Only
        // shown once credentials exist — "no carrier" is already obvious
        // from the card's own Add-credentials state.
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
                    // Surface the failure rather than refreshing over it:
                    // this DELETE was 401 for months and looked like a no-op.
                    const result = await removeShippingConfig(carrier);
                    if (!result.ok) {
                      return { ok: false, message: result.message };
                    }
                    router.refresh();
                    return { ok: true };
                  }
                : undefined
            }
            banner={
              blockers.length > 0 ? (
                <div
                  role="status"
                  className="mb-5 space-y-2 rounded-md border border-[color:var(--signal,#B7410E)]/25 bg-[color:var(--signal,#B7410E)]/[0.04] px-4 py-3"
                >
                  <p className="text-sm font-medium text-foreground">
                    This carrier isn&rsquo;t quoting rates yet
                  </p>
                  <ul className="space-y-1 text-sm text-foreground-secondary">
                    {blockers.map((b) => (
                      <li key={b.code} className="flex gap-2">
                        <span aria-hidden="true">&middot;</span>
                        <span>{b.message}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null
            }
          >
            {editable ? (
              <ShippingConfigForm
                provider={carrier}
                existing={cfg}
                warehouses={warehouses}
              />
            ) : (
              <p className="text-sm text-foreground-tertiary">
                You do not have permission to edit this configuration.
              </p>
            )}
          </ProviderCard>
        );
      })}
    </div>
  );
}
