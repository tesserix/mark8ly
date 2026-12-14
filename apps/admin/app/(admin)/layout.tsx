import type { ReactNode } from "react";
import { cookies, headers } from "next/headers";

import { PasskeyOffer } from "@/components/auth/PasskeyOffer";

import { AdminShell } from "@/components/shell/AdminShell";
import { Toaster } from "@/components/feedback/Toaster";
import { getInStorePermissions } from "@/lib/api/instore-api";
import { getAccountProfile } from "@/lib/api/settings-tier2-api";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { PASSKEY_OFFER_COOKIE } from "@/lib/auth/passkey-offer";

/**
 * Admin route-group layout.
 *
 * Owns the sidebar + topbar chrome for every authenticated admin surface.
 * Because this layout lives at the route-group level and persists across
 * navigations, the sidebar never unmounts — fixing the "flash and come
 * back" behaviour that happened when every page rendered its own
 * `<AdminShell>`.
 *
 * `loading.tsx` and `error.tsx` files inside this group render into the
 * `{children}` slot below, so suspense fallbacks and error boundaries
 * now appear inside the shell instead of replacing the whole page.
 *
 * Session context is fetched here (once per request); Next.js dedupes
 * the same call inside individual pages via React cache, so each page
 * can still read the session for its own data fetching without paying
 * the cost twice.
 */
export default async function AdminLayout({
  children,
}: {
  children: ReactNode;
}) {
  const { tenantName, email, role, memberships, tenantId, userId, stores, currentStore } =
    await getServerSessionContext();

  // Best-effort profile fetch so the header can show the user's avatar
  // and persisted name. Swallow errors — a missing profile just falls
  // back to the email-derived initial.
  const [profile, inStore] = await Promise.all([
    userId && tenantId ? getAccountProfile({ userId, tenantId, email }).catch(() => null) : null,
    // Whether this store sells in store; a viewer can't ask and sees no link.
    userId && tenantId && currentStore
      ? getInStorePermissions(currentStore.id, { userId, tenantId, email })
      : null,
  ]);

  // Set by a fresh non-passkey sign-in; the card clears it (a layout cannot set cookies).
  const offerPasskey = (await cookies()).has(PASSKEY_OFFER_COOKIE);
  const h = await headers();
  const host = h.get("x-forwarded-host") ?? h.get("host") ?? "";

  return (
    <Toaster>
      <PasskeyOffer offered={offerPasskey} host={host} />
      <AdminShell
        tenantName={tenantName}
        userEmail={email}
        userName={profile?.name}
        userAvatarUrl={profile?.avatar_url}
        role={role}
        memberships={memberships}
        currentTenantId={tenantId}
        stores={stores}
        currentStoreId={currentStore?.id}
        userId={userId}
        tenantId={tenantId}
        inStoreEnabled={inStore?.enabled ?? false}
      >
        {children}
      </AdminShell>
    </Toaster>
  );
}
