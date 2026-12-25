"use client";

// apps/storefront/components/ProductDetails.tsx
//
// Client component for the product detail page. Manages the selected
// variant state so the price, stock, and add-to-cart button update
// when the user picks options via the VariantSelector.

import { useCallback, useState } from "react";
import Link from "next/link";
import type {
  StorefrontProduct,
  StorefrontVariant,
} from "@/lib/api/marketplace-api";
import { VariantSelector } from "./VariantSelector";
import { AddToCartButton } from "./AddToCartButton";
import { NotifyMeForm } from "./NotifyMeForm";
import { PersonalisationForm } from "./personalisation/PersonalisationForm";
import {
  toCartPersonalisation,
  validateAnswers,
  type PersonalisationAnswers,
} from "@/lib/personalisation";
import { chooseOptionsLabel } from "@/lib/variant-prompt";
import { variantTitle } from "@/lib/cart";
import { moneyLocale } from "@/lib/money-locale";

interface ProductDetailsProps {
  product: StorefrontProduct;
  /** Needed by the upload routes; the page already resolved it. */
  storeSlug: string;
}

export function ProductDetails({ product, storeSlug }: ProductDetailsProps) {
  const [answers, setAnswers] = useState<PersonalisationAnswers>({});

  const personalisationFields = product.personalisation ?? [];
  const problems = validateAnswers(personalisationFields, answers);
  const personalisation = toCartPersonalisation(personalisationFields, answers);

  // Per-field errors appear once the buyer has started, not before.
  // Marking fields red on a page someone just opened reads as an error
  // they caused. The button says what is wrong from the start; the
  // fields say where, once there is a "where" worth pointing at.
  const started = Object.keys(answers).length > 0;
  const hasOptions = product.options.length > 0;
  const defaultVariant = product.variants[0] ?? null;

  // If there are no options (single variant), pre-select it.
  // Otherwise, null until all options are chosen.
  const [selectedVariant, setSelectedVariant] =
    useState<StorefrontVariant | null>(hasOptions ? null : defaultVariant);

  const handleVariantChange = useCallback(
    (variant: StorefrontVariant | null) => {
      setSelectedVariant(variant);
    },
    [],
  );

  const displayPrice = selectedVariant
    ? formatPrice(selectedVariant.price, selectedVariant.currency_code)
    : formatPriceRange(product.price_range);

  const comparePrice =
    selectedVariant?.compare_at_price &&
    Number.parseFloat(selectedVariant.compare_at_price) >
      Number.parseFloat(selectedVariant.price)
      ? formatPrice(
          selectedVariant.compare_at_price,
          selectedVariant.currency_code,
        )
      : null;

  const inStock = selectedVariant?.in_stock ?? product.variants.some((v) => v.in_stock);
  const lowStock = selectedVariant?.low_stock ?? false;

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <h1 className="font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-4xl leading-tight text-[color:var(--storefront-text,var(--ink-900))]">
          {product.title}
        </h1>
        <div className="flex items-baseline gap-3">
          <p
            className="text-2xl text-[color:var(--storefront-text,var(--ink-900))]"
            style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
          >
            {displayPrice}
          </p>
          {comparePrice && (
            <p
              className="text-lg text-[color:var(--storefront-text,var(--ink-900))] opacity-40 line-through"
              style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
            >
              {comparePrice}
            </p>
          )}
        </div>
      </header>

      {product.description && (
        <p className="whitespace-pre-line text-base leading-7 text-[color:var(--storefront-text,var(--ink-900))] opacity-80">
          {product.description}
        </p>
      )}

      {hasOptions && (
        <section className="border-t border-[color:var(--storefront-text,var(--ink-900))]/10 pt-6">
          <VariantSelector
            options={product.options}
            variants={product.variants}
            onVariantChange={handleVariantChange}
          />
        </section>
      )}

      <div aria-live="polite">
        {/* The button already says "Out of stock"; this line says what to do. */}
        {!inStock && !selectedVariant && product.variants.length > 1 && (
          <p className="text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-70" role="status">
            Sold out. Choose a {(product.options[0]?.name ?? "option").toLowerCase()} to get an email when it&apos;s back.
          </p>
        )}
        {inStock && lowStock && (
          <p className="text-sm text-[color:var(--storefront-warning)]" role="status">
            Low stock — order soon
          </p>
        )}
      </div>

      {personalisationFields.length > 0 && (
        <PersonalisationForm
          storeSlug={storeSlug}
          productId={product.id}
          fields={personalisationFields}
          answers={answers}
          onChange={setAnswers}
          problems={started ? problems : []}
        />
      )}

      {started && problems.length > 0 && (
        <p id="personalisation-blocked" role="alert" className="text-sm text-[color:var(--storefront-danger)]">
          {problems.length === 1
            ? problems[0]!.message
            : `${problems.length} things still need filling in above.`}
        </p>
      )}

      <AddToCartButton
        personalisation={personalisation}
        blockedReason={problems.length > 0 ? "Finish the details above" : undefined}
        productId={product.id}
        variantId={selectedVariant?.id ?? defaultVariant?.id ?? product.id}
        handle={product.handle}
        title={variantTitle(product.title, selectedVariant ?? defaultVariant)}
        priceAmount={
          selectedVariant?.price ??
          defaultVariant?.price ??
          product.price_range.min
        }
        currencyCode={
          selectedVariant?.currency_code ??
          defaultVariant?.currency_code ??
          product.price_range.currency_code
        }
        imageUrl={product.media[0]?.url}
        taxCode={product.tax_code ?? undefined}
        taxRateOverride={product.tax_rate_override ?? undefined}
        taxCategory={product.tax_category ?? undefined}
        weightGrams={
          selectedVariant?.weight_grams ?? defaultVariant?.weight_grams
        }
        lengthCm={
          (selectedVariant?.length_cm ?? defaultVariant?.length_cm)
            ? Number(selectedVariant?.length_cm ?? defaultVariant?.length_cm)
            : undefined
        }
        widthCm={
          (selectedVariant?.width_cm ?? defaultVariant?.width_cm)
            ? Number(selectedVariant?.width_cm ?? defaultVariant?.width_cm)
            : undefined
        }
        heightCm={
          (selectedVariant?.height_cm ?? defaultVariant?.height_cm)
            ? Number(selectedVariant?.height_cm ?? defaultVariant?.height_cm)
            : undefined
        }
        inStock={selectedVariant ? selectedVariant.in_stock : inStock}
        disabled={hasOptions && !selectedVariant}
        disabledReason={
          hasOptions && !selectedVariant
            ? chooseOptionsLabel(product.options.map((o) => o.name))
            : undefined
        }
      />

      {selectedVariant && !selectedVariant.in_stock && (
        <NotifyMeForm key={selectedVariant.id} handle={product.handle} variantId={selectedVariant.id} />
      )}

      {product.categories.length > 0 && (
        <footer className="border-t border-[color:var(--storefront-text,var(--ink-900))]/10 pt-6">
          <p className="text-xs uppercase tracking-widest text-[color:var(--storefront-text,var(--ink-900))] opacity-50">
            {product.categories.length > 1 ? "Categories" : "Category"}
          </p>
          <ul className="mt-2 flex flex-wrap gap-2">
            {product.categories.map((c) => (
              <li key={c.slug}>
                <Link
                  href={`/categories/${encodeURIComponent(c.slug)}`}
                  className="inline-block rounded-full border border-[color:var(--storefront-text,var(--ink-900))]/15 px-3 py-1 text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-80 transition-opacity hover:opacity-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
                >
                  {c.name}
                </Link>
              </li>
            ))}
          </ul>
        </footer>
      )}
    </div>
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

function formatPriceRange(range: {
  min: string;
  max: string;
  currency_code: string;
}): string {
  const min = formatPrice(range.min, range.currency_code);
  const max = formatPrice(range.max, range.currency_code);
  return range.min === range.max ? min : `${min} – ${max}`;
}

