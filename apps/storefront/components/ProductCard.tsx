import Link from "next/link";
import type { StorefrontProduct } from "@/lib/api/marketplace-api";
import { AddToCartButton } from "./AddToCartButton";
import { ProductCardMedia } from "./ProductCardMedia";
import { moneyLocale } from "@/lib/money-locale";

interface Props {
  product: StorefrontProduct;
  priority?: boolean;
}

export function ProductCard({ product, priority }: Props) {
  const href = `/products/${encodeURIComponent(product.handle)}`;
  const { min, max, currency_code } = product.price_range;
  const available = product.variants.filter((v) => v.in_stock);
  const variant = available[0];
  const custom = product.has_personalisation || product.personalisation?.length;
  // Older cached listings omit the flag. Keep those purchases on the detail page.
  const action = custom
    ? "Customise"
    : product.options.length || product.variants.length > 1
      ? "Choose options"
      : product.has_personalisation === undefined
        ? "View product"
        : null;

  return (
    <li className="flex min-w-0 flex-col text-[color:var(--storefront-text,var(--ink-900))]">
      <ProductCardMedia
        media={product.media}
        alt={product.title}
        priority={priority}
        href={href}
      />
      <h3 className="mt-3 font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-lg leading-snug [overflow-wrap:anywhere]">
        <Link href={href} className="underline-offset-4 hover:underline">
          {product.title}
        </Link>
      </h3>
      <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-1 pt-2 text-sm tabular-nums">
        <span>
          {min !== max && "From "}
          {formatPrice(min, currency_code)}
        </span>
        {!variant && <span className="text-xs">Out of stock</span>}
        {variant && available.every((v) => v.low_stock) && (
          <span className="text-xs">Low stock</span>
        )}
      </div>
      {!variant ? (
        <Link
          href={href}
          className="mt-2 flex min-h-11 items-center justify-center rounded-md border border-current/20 text-sm hover:underline"
        >
          View details
        </Link>
      ) : action ? (
        <Link
          href={href}
          className="mt-2 flex min-h-11 items-center justify-center rounded-md border border-current/40 text-sm transition-colors hover:bg-current/5"
        >
          {action}
        </Link>
      ) : (
        <div className="[&>button]:w-full [&>button]:justify-center [&>button]:px-2 [&>div]:w-full [&>div]:flex-wrap [&>div]:justify-between">
          <AddToCartButton
            productId={product.id}
            variantId={variant.id}
            handle={product.handle}
            title={product.title}
            priceAmount={variant.price}
            currencyCode={variant.currency_code}
            imageUrl={product.media[0]?.url}
            inStock={variant.in_stock}
            taxCode={product.tax_code ?? undefined}
            taxRateOverride={product.tax_rate_override ?? undefined}
            taxCategory={product.tax_category ?? undefined}
            weightGrams={variant.weight_grams}
            lengthCm={variant.length_cm ? Number(variant.length_cm) : undefined}
            widthCm={variant.width_cm ? Number(variant.width_cm) : undefined}
            heightCm={variant.height_cm ? Number(variant.height_cm) : undefined}
          />
        </div>
      )}
    </li>
  );
}

function formatPrice(amount: string, currencyCode: string): string {
  const n = Number.parseFloat(amount);
  if (!Number.isFinite(n)) return `${currencyCode} ${amount}`;
  try {
    return new Intl.NumberFormat(moneyLocale(currencyCode), {
      style: "currency",
      currency: currencyCode,
    }).format(n);
  } catch {
    return `${currencyCode} ${amount}`;
  }
}
