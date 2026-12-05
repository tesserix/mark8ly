import type { ReactNode } from "react";
import { cookies, headers } from "next/headers";
import { AccountSidebar } from "@/components/AccountSidebar";
import { AccountMobileNav } from "@/components/AccountMobileNav";
import { StorefrontNav } from "@/components/StorefrontNav";
import { decodeSessionForScope } from "@/lib/session";
import { resolveStoreSlug } from "@/lib/slug";
import { enrollCustomer } from "@/lib/api/loyalty";

function storefrontKey(): string {
  return process.env.MARKETPLACE_STOREFRONT_KEY ?? "";
}

interface AccountLayoutProps {
  children: ReactNode;
}

export default async function AccountLayout({ children }: AccountLayoutProps) {
  // Auto-enroll on any /account/* visit. Backend enroll is idempotent —
  // returns the existing record for already-enrolled customers — so this
  // is a single cheap DB lookup. Catches customers who signed up before
  // the loyalty program went live and never passed through /account/loyalty.
  const cookieStore = await cookies();
  const sessionCookie = cookieStore.get("mp_customer_session")?.value;
  const h = await headers();
  const storeSlug = await resolveStoreSlug(h.get("host"));
  const session = sessionCookie
    ? decodeSessionForScope(sessionCookie, { storeSlug })
    : null;

  if (session) {
    const referralCode = cookieStore.get("mp_referral")?.value;
    await enrollCustomer(
      storeSlug,
      storefrontKey(),
      session.email,
      undefined,
      referralCode,
    );
  }

  return (
    <div className="min-h-screen bg-[color:var(--storefront-background,var(--paper-200))]">
      <StorefrontNav />
      <div className="mx-auto max-w-4xl px-4 py-12">
        {/* Mobile nav - horizontal scroll */}
        <AccountMobileNav />

        <div className="flex gap-8">
          <aside className="hidden w-48 shrink-0 md:block">
            <AccountSidebar />
          </aside>
          <main className="min-w-0 flex-1">{children}</main>
        </div>
      </div>
    </div>
  );
}
