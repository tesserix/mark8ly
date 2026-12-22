import { revalidatePath } from "next/cache";
import { noAccess, ReadOnlyFor } from "@/components/layout/NoAccess";
import {
  canEditSettings,
  getServerSessionContext,
} from "@/lib/auth/serverSession";
import { getLoyaltyMember, adjustPoints } from "@/lib/api/loyalty-api";
import { Breadcrumbs } from "@/components/layout";
import { MemberDetailPanel } from "@/components/marketing/loyalty/MemberDetailPanel";

interface MemberDetailPageProps {
  params: Promise<{ id: string }>;
}

export default async function MemberDetailPage({
  params,
}: MemberDetailPageProps) {
  const denied = await noAccess("/marketing/loyalty/members/[id]");
  if (denied) return denied;

  const { id } = await params;
  const {
    tenantName,
    email,
    role,
    memberships,
    tenantId,
    userId,
    currentStore,
  } = await getServerSessionContext();

  const editable = canEditSettings(role);

  if (!currentStore) {
    return (
              <p className="text-sm text-danger">
          No store found.
        </p>
    );
  }

  const session = { userId, tenantId };
  const result = await getLoyaltyMember(currentStore.id, id, session);

  if (!result) {
    return (
      <div className="flex flex-col gap-6">
        <Breadcrumbs
          items={[
            { label: "Marketing", href: "/marketing/campaigns" },
            { label: "Loyalty", href: "/marketing/loyalty" },
            { label: "Not found" },
          ]}
        />
        <ReadOnlyFor route="/marketing/loyalty/members/[id]" />
        <p className="text-sm text-foreground-tertiary">Member not found.</p>
      </div>
    );
  }

  const storeId = currentStore.id;

  async function handleAdjust(
    points: number,
    description: string,
  ): Promise<boolean> {
    "use server";
    const ok = await adjustPoints(storeId, id, { points, description }, session);
    // Without this the balance and history stayed stale until a manual
    // reload, so a merchant would think the adjustment failed.
    if (ok) revalidatePath(`/marketing/loyalty/members/${id}`);
    return ok;
  }

  const displayName =
    result.data.customer_name?.trim() ||
    result.data.customer_email ||
    "Member";

  return (
    <div className="flex flex-col gap-8">
      <Breadcrumbs
        items={[
          { label: "Marketing", href: "/marketing/campaigns" },
          { label: "Loyalty", href: "/marketing/loyalty" },
          { label: displayName },
        ]}
      />
      <ReadOnlyFor route="/marketing/loyalty/members/[id]" />
      <MemberDetailPanel
        member={result.data}
        transactions={result.transactions}
        editable={editable}
        onAdjust={handleAdjust}
      />
    </div>
  );
}
