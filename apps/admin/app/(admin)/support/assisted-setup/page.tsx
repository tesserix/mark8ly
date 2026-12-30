import { noAccess } from "@/components/layout/NoAccess";
import { canEdit } from "@/lib/auth/page-access";
import { AdminPage, ReadOnlyNotice } from "@/components/layout";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { AssistedSetupClient } from "@/components/support/AssistedSetupClient";

/** /support/assisted-setup — set the store up from the seller's files, with AI or the Mark8ly team. */
export default async function AssistedSetupPage() {
  const denied = await noAccess("/support/assisted-setup");
  if (denied) return denied;

  const { role, currentStore } = await getServerSessionContext();
  const editable = canEdit(role, "/support/assisted-setup");

  return (
    <AdminPage
      eyebrow="Support"
      title="Set up your store from your files"
      description="Bring your products and photos from wherever you sell now. You set up payments and shipping."
      readOnlyNotice={!editable && role ? <ReadOnlyNotice role={role} /> : undefined}
    >
      {currentStore ? (
        <AssistedSetupClient storeId={currentStore.id} editable={editable} currency={currentStore.currency_code} />
      ) : (
        <p className="text-sm text-foreground-secondary">Create a store first, then come back here.</p>
      )}
    </AdminPage>
  );
}
