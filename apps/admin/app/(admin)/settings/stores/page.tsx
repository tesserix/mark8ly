import { noAccess } from "@/components/layout/NoAccess";
import { AdminPage, PageSection, ReadOnlyNotice } from "@/components/layout";
import { StoresList } from "@/components/settings/StoresList";
import { GeneralSettingsForm } from "@/components/settings/GeneralSettingsForm";
import {
  canEditSettings,
  getServerSessionContext,
} from "@/lib/auth/serverSession";
import {
  listCountries,
  listCurrencies,
  listTimezones,
} from "@/lib/api/platform-api";
import { getSubscription } from "@/lib/api/subscription/billing";
import { featureLimit } from "@/lib/api/subscription/schemas/billing";
import { isSupportedStoreCountry } from "@repo/ui/shipping-countries";

/**
 * /settings/stores — multi-store index + current-store identity editor.
 *
 * Merged from the old /settings/general page so merchants see the full
 * store list and the active store's editable fields (display name, etc.)
 * in one place. Most identity fields are locked after onboarding — slug
 * breaks URLs, currency affects billing, country drives tax — so they
 * route to support.
 */
export default async function StoresIndexPage() {
  const denied = await noAccess("/settings/stores");
  if (denied) return denied;

  const {
    tenantName,
    email,
    tenant,
    role,
    memberships,
    tenantId,
    stores,
    currentStore,
  } = await getServerSessionContext();
  const canManage = canEditSettings(role);

  const [countries, currencies, timezones, plan] = await Promise.all([
    // Same countries as sign-up: a store elsewhere would have no working carrier.
    listCountries().then((all) => all.filter((c) => isSupportedStoreCountry(c.code))),
    listCurrencies(),
    listTimezones(),
    currentStore ? getSubscription(currentStore.id).catch(() => null) : null,
  ]);
  // Mirrors the server's checkStoreLimit (platform/store/service.go): archived
  // stores don't count, a negative limit is no cap. An unreadable plan is
  // treated as one store, which is what the server assumes too.
  const storeLimit = plan ? featureLimit(plan, "stores") : 1;
  const openStores = stores.filter((s) => s.status !== "archived").length;
  const canAddStore = canManage && (storeLimit < 0 || openStores < storeLimit);

  return (
          <AdminPage
        eyebrow="Store"
        title="Stores"
        description={
          <>
            Every storefront under {tenantName}. Switch between stores to edit
            their settings
            {canAddStore
              ? ", or add a new one to run a second brand from the same account."
              : "."}
            {canManage && !canAddStore &&
              ` Your plan includes ${storeLimit === 1 ? "one store" : `${storeLimit} stores`}. Contact support if you need another.`}
          </>
        }
        readOnlyNotice={
          !canManage && role ? <ReadOnlyNotice role={role} /> : undefined
        }
      >
        <StoresList
          stores={stores}
          currentStoreId={currentStore?.id ?? ""}
          canAddStore={canAddStore}
          countries={countries}
          currencies={currencies}
        />

        <PageSection
          eyebrow="Current store"
          title="Store identity"
          description="Details for the store you're currently managing. Some fields are locked after onboarding — contact support to change them."
        >
          {tenant && currentStore ? (
            <GeneralSettingsForm
              tenant={tenant}
              store={currentStore}
              editable={canManage}
              timezones={timezones}
            />
          ) : (
            <p className="text-sm text-danger">
              We couldn&apos;t load your store details. Please refresh, or
              contact support if the problem persists.
            </p>
          )}
        </PageSection>
      </AdminPage>
  );
}
