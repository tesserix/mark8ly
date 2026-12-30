import type { Metadata } from "next";
import { headers } from "next/headers";
import { BrandBar } from "@repo/ui/brand-bar";

import { PlatformApiError, verifyOwnershipTransfer } from "@/lib/api/platform-api";
import { AcceptTransferForm } from "@/components/auth/AcceptTransferForm";

export const metadata: Metadata = { title: "Accept ownership" };

/**
 * /accept-transfer?token=… — the new owner lands here from the email. It is
 * behind the session gate on purpose: only the admin it was sent to, signed
 * in to this store, can accept (#1699).
 */
export default async function AcceptTransferPage({
  searchParams,
}: {
  searchParams: Promise<{ token?: string }>;
}) {
  const { token = "" } = await searchParams;
  const tenantId = (await headers()).get("x-session-tenant-id") ?? "";
  if (!token || !tenantId) {
    return <Shell title="Link not valid" message="This link is incomplete. Open it again from the email." />;
  }

  let view;
  try {
    view = await verifyOwnershipTransfer(tenantId, token);
  } catch (err) {
    const message =
      err instanceof PlatformApiError
        ? err.message
        : "We couldn't check this transfer. Please try again or contact support.";
    return <Shell title="Transfer not available" message={message} />;
  }

  const expires = new Date(view.expires_at).toLocaleDateString(undefined, {
    day: "numeric",
    month: "long",
    year: "numeric",
  });
  return (
    <Shell
      title={`Become the owner of ${view.store_name}`}
      message={`${view.from_email} wants to hand the store to you. You'll get billing, domains, app credentials and the right to delete the account. ${view.from_email} becomes an admin. This offer ends on ${expires}.`}
    >
      <AcceptTransferForm token={token} />
    </Shell>
  );
}

function Shell({ title, message, children }: { title: string; message: string; children?: React.ReactNode }) {
  return (
    <>
      <BrandBar homeHref={process.env.NEXT_PUBLIC_MARKETING_URL || "https://mark8ly.com"} />
      <main id="main" className="px-6 py-16 sm:py-24">
        <div className="mx-auto w-full max-w-md space-y-6">
          <header className="space-y-2">
            <p className="eyebrow">Store ownership</p>
            <h1 className="font-serif text-3xl font-medium tracking-tight text-foreground">{title}</h1>
            <p className="text-base leading-7 text-foreground-secondary">{message}</p>
          </header>
          {children}
        </div>
      </main>
    </>
  );
}
