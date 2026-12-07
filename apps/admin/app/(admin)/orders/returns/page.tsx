// Admin RMA inbox — every return/replace request for the current store,
// with approve / reject / pickup-details actions. The server component
// shell loads the initial list; interactions happen in the client
// component (ReturnsInbox) via the same-origin proxy under
// /api/admin/stores/:storeId/returns/*.

import { noAccess, ReadOnlyFor } from "@/components/layout/NoAccess";
import { canEdit } from "@/lib/auth/page-access";
import { AdminPage } from "@/components/layout";
import { ReturnsInbox } from "@/components/orders/ReturnsInbox";
import { listReturns } from "@/lib/api/marketplace-api";
import { getServerSessionContext } from "@/lib/auth/serverSession";

const DESCRIPTION =
  "Customer return and replacement requests. Approve to trigger pickup / reship, or reject with a reason.";

export default async function ReturnsPage() {
  const denied = await noAccess("/orders/returns");
  if (denied) return denied;

  const session = await getServerSessionContext();
  const { currentStore, userId, tenantId, role } = session;

  if (!currentStore) {
    return (
      <AdminPage readOnlyNotice={<ReadOnlyFor route="/orders/returns" />} eyebrow="Operations" title="Returns & replacements" description={DESCRIPTION}>
        <p className="text-sm text-foreground-tertiary">
          Select a store to view return requests.
        </p>
      </AdminPage>
    );
  }

  const initialReturns =
    (await listReturns(currentStore.id, { userId, tenantId })) ?? [];

  return (
    <AdminPage readOnlyNotice={<ReadOnlyFor route="/orders/returns" />}
      eyebrow="Operations"
      title="Returns & replacements"
      description={DESCRIPTION}
    >
      <ReturnsInbox
        storeId={currentStore.id}
        initialReturns={initialReturns}
        editable={canEdit(role, "/orders/returns")}
      />
    </AdminPage>
  );
}
