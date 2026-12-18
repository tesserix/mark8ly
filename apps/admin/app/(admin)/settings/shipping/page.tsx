import { noAccess } from "@/components/layout/NoAccess";
import { canEdit } from "@/lib/auth/page-access";
import { AdminPage, ReadOnlyNotice } from "@/components/layout";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import {
  getSupportedProviders,
  listShippingConfigs,
} from "@/lib/api/settings-api";
import { getDeliverySettings } from "@/lib/api/delivery-api";
import { listWarehouses } from "@/lib/api/warehouses-api";
import { ShippingSettingsClient } from "@/components/settings/ShippingSettingsClient";
import { WarehousesSettingsClient } from "@/components/settings/WarehousesSettingsClient";
import { WatchHowLink } from "@/components/support/WatchHowLink";

/**
 * /settings/shipping — the whole "where do we ship from, and with whom"
 * job on one page (#177 PR 5d).
 *
 * Two sections, deliberately in this order: the warehouses a store ships
 * FROM, then the carriers that quote against them. A carrier cannot quote
 * without an origin, so a merchant who arrives with neither is walked
 * through it in the order the dependency actually runs — rather than
 * meeting a carrier form that sends them to another page and back.
 *
 * Same page is not the same object. The address lives on the warehouse and
 * nowhere else; the carrier binds to it by id. That separation is the
 * whole of #177, and it survives the shared page.
 */
export default async function ShippingSettingsPage() {
  const denied = await noAccess("/settings/shipping");
  if (denied) return denied;

  const {
    tenantName,
    email,
    role,
    memberships,
    tenantId,
    userId,
    currentStore,
  } = await getServerSessionContext();

  const editable = canEdit(role, "/settings/shipping");
  const country = currentStore?.country_code;

  return (
    <AdminPage
      eyebrow="Selling"
      title="Shipping"
      description="Set your delivery prices and couriers, and record tracking for orders you deliver yourself."
      readOnlyNotice={
        !editable && role ? <ReadOnlyNotice role={role} /> : undefined
      }
    >
      {currentStore ? (
        <ShippingSettingsContent
          storeId={currentStore.id}
          userId={userId}
          tenantId={tenantId}
          owner={role === "owner"}
          editable={editable}
          storeCountry={(currentStore.country_code ?? "").toUpperCase()}
        />
      ) : (
        <p className="text-sm text-danger">
          No store found. Please create a store before configuring shipping.
        </p>
      )}
    </AdminPage>
  );
}

async function ShippingSettingsContent({
  storeId,
  userId,
  tenantId,
  editable,
  owner,
  storeCountry,
}: {
  storeId: string;
  userId: string;
  tenantId: string;
  editable: boolean;
  owner: boolean;
  storeCountry: string;
}) {
  const session = { userId, tenantId };
  const [supported, configs, warehouses, delivery] = await Promise.all([
    getSupportedProviders(storeId, session),
    listShippingConfigs(storeId, session),
    listWarehouses(storeId, session),
    getDeliverySettings(storeId, session),
  ]);

  if (!supported) {
    return (
      <p className="border-t border-border-subtle py-10 text-sm text-foreground-tertiary">
        Unable to load supported carriers for this store. Please try again
        later.
      </p>
    );
  }

  return (
    <div className="space-y-12">
      {configs.length === 0 && <WatchHowLink placement="shipping" />}
      <section id="warehouses" className="scroll-mt-24 space-y-5">
        <div className="space-y-1.5">
          <h2 className="font-serif text-xl text-foreground">Ships from</h2>
          <p className="max-w-2xl text-sm text-foreground-secondary">
            Your pickup locations. Orders are allocated to them in the order
            listed here.
          </p>
        </div>
        <WarehousesSettingsClient
          warehouses={warehouses}
          editable={editable}
          storeCountry={storeCountry}
        />
      </section>

      <section id="carriers" className="scroll-mt-24 space-y-5">
        <div className="space-y-1.5">
          <h2 className="font-serif text-xl text-foreground">Delivery</h2>
          <p className="max-w-2xl text-sm text-foreground-secondary">
            Choose how you deliver, then follow the steps below.
          </p>
        </div>
        <ShippingSettingsClient
          supported={supported}
          configs={configs}
          warehouses={warehouses}
          editable={editable}
          storeCountry={storeCountry}
          owner={owner}
          delivery={delivery}
        />
      </section>
    </div>
  );
}
