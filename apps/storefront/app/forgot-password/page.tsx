import type { Metadata } from "next";
import { headers } from "next/headers";
import { notFound } from "next/navigation";
import { resolveStoreSlug } from "@/lib/slug";
import { fetchStoreBySlug } from "@/lib/api/platform-api";
import { ForgotPasswordForm } from "@/components/auth/ForgotPasswordForm";
import { StorefrontNav } from "@/components/StorefrontNav";
import { isCognito } from "@/lib/auth/auth-provider";

export const metadata: Metadata = {
  title: "Reset password",
  robots: { index: false, follow: false },
};

/** /forgot-password — Cognito only; auth-bff (GKE) has no shopper reset. */
export default async function ForgotPasswordPage() {
  if (!isCognito()) notFound();
  const h = await headers();
  const storeSlug = await resolveStoreSlug(h.get("host"));
  const store = await fetchStoreBySlug(storeSlug).catch(() => null);

  return (
    <div className="min-h-screen bg-[color:var(--storefront-background,var(--paper-200))]">
      <StorefrontNav storeName={store?.name} />
      <main id="main" className="mx-auto max-w-md px-6 py-16 sm:px-8 sm:py-24">
        <header className="space-y-2">
          <p className="text-[11px] font-semibold uppercase tracking-[0.24em] text-[color:var(--storefront-text,var(--ink-900))] opacity-55">
            {store?.name ?? "Store"}
          </p>
          <h1 className="font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-3xl font-medium text-[color:var(--storefront-text,var(--ink-900))]">
            Reset password
          </h1>
        </header>
        <ForgotPasswordForm />
      </main>
    </div>
  );
}
