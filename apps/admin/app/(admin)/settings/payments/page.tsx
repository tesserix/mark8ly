import { noAccess } from "@/components/layout/NoAccess";
import { canEdit } from "@/lib/auth/page-access";
import { AdminPage, ReadOnlyNotice } from "@/components/layout";
import {
  getServerSessionContext,
} from "@/lib/auth/serverSession";
import {
  getSupportedProviders,
  getTaxConfig,
  listPaymentConfigs,
} from "@/lib/api/settings-api";
import { PaymentSettingsClient } from "@/components/settings/PaymentSettingsClient";
import { WatchHowLink } from "@/components/support/WatchHowLink";
import { razorpayWebhookUrl } from "@/lib/settings/razorpay-keys";

/**
 * /settings/payments — payment gateway + tax configuration.
 *
 * Fetches three things in parallel:
 *   1. supported-providers — the country-allowed payment catalogue, so the
 *      UI can render one card per provider instead of a dead-end empty state.
 *   2. existing configs — to hydrate the cards that are already saved.
 *   3. tax config — folded into this page as a section below the providers.
 */
export default async function PaymentSettingsPage() {
  const denied = await noAccess("/settings/payments");
  if (denied) return denied;

  const { tenantName, email, role, memberships, tenantId, userId, currentStore } =
    await getServerSessionContext();

  const editable = canEdit(role, "/settings/payments");
  const country = currentStore?.country_code;

  return (
          <AdminPage
        eyebrow="Selling"
        title="Payments & tax"
        description={
          <>
            How your store{country ? ` (${country})` : ""} takes payments and
            works out tax at checkout. The options depend on your store&apos;s country.
          </>
        }
        readOnlyNotice={!editable && role ? <ReadOnlyNotice role={role} /> : undefined}
      >
        {currentStore ? (
          <PaymentSettingsContent
            storeId={currentStore.id}
            userId={userId}
            tenantId={tenantId}
            editable={editable}
            razorpayWebhookUrl={razorpayWebhookUrl(
              process.env.NEXT_PUBLIC_MARKETING_URL || "https://mark8ly.com",
              currentStore.slug,
            )}
            stripeConnectEnabled={process.env.STRIPE_CONNECT_ENABLED === "true"}
            squareConnectEnabled={process.env.SQUARE_CONNECT_ENABLED === "true"}
          />
        ) : (
          <p className="text-sm text-danger">
            No store found. Please create a store before configuring payments.
          </p>
        )}
      </AdminPage>
  );
}

async function PaymentSettingsContent({
  storeId,
  userId,
  tenantId,
  editable,
  razorpayWebhookUrl,
  stripeConnectEnabled,
  squareConnectEnabled,
}: {
  storeId: string;
  userId: string;
  tenantId: string;
  editable: boolean;
  razorpayWebhookUrl: string;
  stripeConnectEnabled: boolean;
  squareConnectEnabled: boolean;
}) {
  const session = { userId, tenantId };
  const [supported, configs, taxConfig] = await Promise.all([
    getSupportedProviders(storeId, session),
    listPaymentConfigs(storeId, session),
    getTaxConfig(storeId, session),
  ]);

  if (!supported) {
    return (
      <p className="border-t border-border-subtle py-10 text-sm text-foreground-tertiary">
        Unable to load supported providers for this store. Please try again
        later.
      </p>
    );
  }

  return (
    <>
      {!configs.some((c) => c.is_active) && <WatchHowLink placement="payments" />}
      <PaymentSettingsClient
        supported={supported}
        configs={configs}
        editable={editable}
        taxConfig={taxConfig}
        razorpayWebhookUrl={razorpayWebhookUrl}
        stripeKeyMode={process.env.STRIPE_KEY_MODE === "live" ? "live" : process.env.STRIPE_KEY_MODE === "test" ? "test" : undefined}
        stripeConnectEnabled={stripeConnectEnabled}
        squareConnectEnabled={squareConnectEnabled}
      />
    </>
  );
}
