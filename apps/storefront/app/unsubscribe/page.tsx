import type { Metadata } from "next";
import { headers } from "next/headers";
import { resolveStoreSlug } from "@/lib/slug";
import { fetchStoreBySlug } from "@/lib/api/platform-api";
import { StorefrontNav } from "@/components/StorefrontNav";
import { UnsubscribeForm } from "./UnsubscribeForm";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Unsubscribe", robots: { index: false, follow: false } };

/** /unsubscribe?t=… — the footer link in every campaign email. */
export default async function UnsubscribePage({ searchParams }: { searchParams: Promise<{ t?: string }> }) {
  const { t = "" } = await searchParams;
  const storeSlug = await resolveStoreSlug((await headers()).get("host"));
  const store = await fetchStoreBySlug(storeSlug).catch(() => null);
  const name = store?.name ?? "this store";

  return (
    <div className="min-h-screen bg-[color:var(--storefront-background,var(--paper-200))]">
      <StorefrontNav storeName={store?.name} />
      <main
        id="main"
        className="mx-auto max-w-md space-y-6 px-6 py-16 text-[color:var(--storefront-text,var(--ink-900))] sm:px-8 sm:py-24"
      >
        <h1 className="font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-3xl font-medium">
          Email preferences
        </h1>
        <UnsubscribeForm token={t} storeName={name} />
      </main>
    </div>
  );
}
