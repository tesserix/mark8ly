import { noAccess } from "@/components/layout/NoAccess";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { listSegments } from "@/lib/api/campaigns-api";
import { getBranding } from "@/lib/api/marketplace-api";
import { CampaignWizard } from "@/components/marketing/campaigns/CampaignWizard";

export default async function NewCampaignPage() {
  const denied = await noAccess("/marketing/campaigns/new");
  if (denied) return denied;

  const session = await getServerSessionContext();
  const {
    tenantName,
    email,
    role,
    memberships,
    tenantId,
    userId,
    currentStore,
  } = session;

  if (!currentStore) {
    return (
              <main className="space-y-10">
          <h1 className="font-serif text-3xl font-medium text-ink-900">
            No store selected
          </h1>
          <p className="text-sm text-ink-500">
            Set up a store before creating campaigns.
          </p>
        </main>
    );
  }

  const [segmentsResult, branding] = await Promise.all([
    listSegments(currentStore.id, { userId, tenantId }),
    getBranding(currentStore.id, { userId, tenantId }).catch(() => null),
  ]);
  const segments = segmentsResult?.data ?? [];

  return (
          <main className="space-y-10">
        <header className="space-y-3">
          <p className="eyebrow">Marketing</p>
          <h1 className="font-serif text-5xl font-medium tracking-tight text-foreground">
            New campaign
          </h1>
        </header>

        <CampaignWizard
          storeId={currentStore.id}
          segments={segments}
          // null = couldn't load branding; the server still checks on send.
          replyTo={branding ? branding.support_email.trim() : null}
        />
      </main>
  );
}
