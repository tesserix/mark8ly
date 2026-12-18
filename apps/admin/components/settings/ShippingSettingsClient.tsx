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
import { ShiprocketConnection } from "./ShiprocketConnection";
import { ShippitConnection } from "./ShippitConnection";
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
  owner?: boolean;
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
  owner = false,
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
  const showShippit =
    supported.shippit_manual_setup === true && storeCountry.toUpperCase() === "AU";
  // The guided setup is the only entry point, even with stale carrier metadata.
  const carriers = supported.shipping_carriers.filter(
    (carrier) => carrier !== "shippit" && carrier !== "shiprocket",
  );
  const managed = configs.filter(
    (config) => {
      if (config.provider === "mark8ly_mock_shiprocket") {
        return storeCountry.toUpperCase() === "IN" && config.mode === "test" && config.simulation === true;
      }
      return config.ownership === "platform" || config.provider.startsWith("mark8ly_");
    },
  );
  const showManaged =
    managed.length > 0 || ["AU", "IN"].includes(storeCountry.toUpperCase());

  return (
    <div className="space-y-8">
      {showManaged && (
        <section
          aria-label="Mark8ly shipping"
          className="rounded-lg border border-border-subtle bg-background-secondary p-5 space-y-3"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="font-serif text-xl text-foreground">
              Mark8ly shipping
            </h3>
            <span className="text-xs text-foreground-secondary">
              Included · Managed by Mark8ly
            </span>
          </div>
          <p className="text-sm text-foreground-secondary">
            Rates, shipping labels and tracking updates stay in Mark8ly. You do
            not need an API key. This connection stays with your store when you
            add your own delivery partners.
          </p>
          {managed.length === 0 ? (
            <p role="status" className="text-sm text-foreground-secondary">
              Mark8ly is finishing setup for your country. Your own delivery
              options remain available.
            </p>
          ) : (
            managed.map((config) => {
              const blockers = readinessFor(config, warehouses.length);
              return (
                <div key={config.provider} className="space-y-1 text-sm">
                  {config.provider === "mark8ly_mock_shiprocket" ? (
                    <details>
                      <summary className="cursor-pointer font-medium">
                        Shiprocket · India domestic simulation
                      </summary>
                      <ol className="mt-2 list-decimal space-y-1 pl-5">
                        <li>Check the Indian pickup warehouse and its six-digit PIN under Ships from.</li>
                        <li>Choose connected couriers under Your delivery options. At checkout, use a weighted product, an Indian address and INR. Select a simulated Shiprocket rate.</li>
                        <li>Open the test order in Orders, generate a watermarked label and refresh tracking. No real pickup or postage is booked.</li>
                      </ol>
                      {owner && editable && (
                        <ShiprocketConnection
                          warehouses={warehouses}
                          saved={configByCarrier.has("shiprocket")}
                        />
                      )}
                    </details>
                  ) : config.simulation && (
                    <p>
                      No carrier is contacted. Labels, rates and tracking events
                      are simulated for development testing.
                    </p>
                  )}
                  <p className="font-medium">
                    {config.simulation ||
                    config.provider.startsWith("mark8ly_mock_")
                      ? "Simulation · No real shipments"
                      : config.mode === "test"
                        ? "Sandbox · Test shipments only"
                        : "Carrier connection available"}
                  </p>
                  {blockers.length > 0 ? (
                    <ul className="text-foreground-secondary">
                      {blockers.map((blocker) => (
                        <li key={blocker.code}>{blocker.message}</li>
                      ))}
                    </ul>
                  ) : (
                    <p className="text-foreground-secondary">
                      Ships from{" "}
                      {config.warehouse_name || "your default warehouse"}.
                      Generate labels and view tracking from each order.
                    </p>
                  )}
                </div>
              );
            })
          )}
        </section>
      )}
      <section aria-label="Your delivery partners" className="space-y-3">
        <h3 className="font-serif text-xl text-foreground">
          Your delivery partners
        </h3>
        <p className="text-sm text-foreground-secondary">
          Connect a supported carrier account to use your own rates. For other
          couriers, add a name and tracking link under your own delivery
          options.
        </p>
        {!showShippit && carriers.length === 0 && (
          <p className="text-sm text-foreground-tertiary">
            No shipping carriers are currently available for{" "}
            {supported.country_name} ({supported.country_code}).
          </p>
        )}
        {showShippit && (
          <ShippitConnection
            key={warehouses.map((wh) => wh.id).join(",")}
            warehouses={warehouses}
            editable={editable}
            available
            existing={configByCarrier.get("shippit")}
          />
        )}
        {carriers.map((carrier) => {
          const cfg = configByCarrier.get(carrier);
          const configured = Boolean(cfg);
          // Everything standing between this carrier and a live rate. Only
          // shown once credentials exist — "no carrier" is already obvious
          // from the card's own Add-credentials state.
          const blockers = configured
            ? readinessFor(cfg, warehouses.length)
            : [];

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
      </section>
      {delivery && (
        <section aria-label="Your delivery options" className="space-y-5">
          <ModeSwitch
            mode={delivery.mode}
            editable={editable}
            hasShipEngine={managed.some(({ provider }) =>
              ["mark8ly_shipengine", "mark8ly_mock_shipengine"].includes(provider),
            )}
          />
          {delivery.mode === "own" && (
            <OwnDeliverySettings settings={delivery} editable={editable} />
          )}
        </section>
      )}
    </div>
  );
}
