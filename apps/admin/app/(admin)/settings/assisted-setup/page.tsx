import { noAccess } from "@/components/layout/NoAccess";
import { canEdit } from "@/lib/auth/page-access";
import { AdminPage, ReadOnlyNotice } from "@/components/layout";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { AssistedSetupClient } from "@/components/settings/AssistedSetupClient";

/** /settings/assisted-setup — hand catalogue data and images to the Mark8ly team (once per store). */
export default async function AssistedSetupPage() {
  const denied = await noAccess("/settings/assisted-setup");
  if (denied) return denied;

  const { role, currentStore } = await getServerSessionContext();
  const editable = canEdit(role, "/settings/assisted-setup");

  return (
    <AdminPage
      eyebrow="Getting started"
      title="Get help setting up your store"
      description="Share your catalogue and images and our team will create and configure your store for you. You set up payments and shipping yourself."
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
