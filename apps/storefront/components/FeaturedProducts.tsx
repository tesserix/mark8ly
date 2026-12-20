// apps/storefront/components/FeaturedProducts.tsx
//
// Home-page section that fetches the first page of published products
// and renders up to 8 cards as a "Featured" grid. Degrades to nothing
// when the store has no products yet.

import { ProductCard } from "@/components/ProductCard";
import Link from "next/link";

import { listProducts } from "@/lib/api/marketplace-api";

export interface FeaturedProductsProps {
  storeSlug: string;
  max?: number;
}

export async function FeaturedProducts({ storeSlug, max = 8 }: FeaturedProductsProps) {
  const response = await listProducts(storeSlug, { pageSize: max });
  const products = response?.data ?? [];
  if (products.length === 0) return null;

  return (
    <section
      aria-label="Featured products"
      className="mt-16 border-t border-[color:var(--storefront-text,var(--ink-900))]/10 pt-12"
    >
      <header className="mb-8 flex flex-wrap items-end justify-between gap-4">
        <h2 className="font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-3xl text-[color:var(--storefront-text,var(--ink-900))]">
          Featured
        </h2>
        <Link
          href="/products"
          className="text-sm text-[color:var(--storefront-accent,var(--moss-700))] underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
        >
          Shop all →
        </Link>
      </header>
      <ul className="grid grid-cols-1 min-[380px]:grid-cols-2 gap-x-4 gap-y-10 sm:grid-cols-3 lg:grid-cols-4">
        {products.map((p, i) => (
          <ProductCard key={p.id} product={p} priority={i === 0} />
        ))}
      </ul>
    </section>
  );
}
