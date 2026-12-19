import { noAccess } from "@/components/layout/NoAccess";
import { canEdit } from "@/lib/auth/page-access";
import { AdminPage, ReadOnlyNotice } from "@/components/layout";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { AssistedSetupClient } from "@/components/support/AssistedSetupClient";

/** /support/assisted-setup — hand catalogue data and images to the Mark8ly team (once per store). */
export default async function AssistedSetupPage() {
  const denied = await noAccess("/support/assisted-setup");
  if (denied) return denied;

  const { role, currentStore } = await getServerSessionContext();
  const editable = canEdit(role, "/support/assisted-setup");

  return (
    <AdminPage
      eyebrow="Support"
      title="Get help setting up your store"
      description="Send us your catalogue and photos — we'll set up your store. You set up payments and shipping."
      readOnlyNotice={!editable && role ? <ReadOnlyNotice role={role} /> : undefined}
    >
      {currentStore ? (
        <AssistedSetupClient storeId={currentStore.id} editable={editable} />
      ) : (
        <p className="text-sm text-foreground-secondary">Create a store first, then come back here.</p>
      )}
    </AdminPage>
  );
}
