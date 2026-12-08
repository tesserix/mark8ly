'use client'

/**
 * PricingClient — interactive Starter card. Anything bigger is talk-to-us.
 *
 * Design rules (non-negotiable):
 *  - Paper / Ink / Moss only. No other decorative colours.
 *  - Hairline column separators; NO bordered card boxes.
 *  - Source Serif 4 for plan names and display prices.
 *  - Source Sans 3 for body, taglines, feature lists, CTAs.
 *  - No emoji. No urgency copy.
 */

import { useState } from 'react'
import {
  Money,
  PlanBadge,
  getPlanPrice,
  type Currency,
  type SharedPlan,
  type SharedPricingCatalogue,
  type PlanPrice,
} from '@repo/ui/subscription'
import { pricingCopy } from '@/lib/copy/pricing'

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

type BillingPeriod = 'monthly' | 'annual'

interface PricingClientProps {
  currency: Currency
  pricing: SharedPricingCatalogue
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// No tax disclosure is rendered for any currency, AUD included: Tesserix is
// not GST-registered, so no GST is charged and none may be disclosed. The AU
// catalogue prices stay GST-exclusive; the copy returns if we register (#699).

// ---------------------------------------------------------------------------
// Sub-components
// ---------------------------------------------------------------------------

interface FeatureDotProps {
  children: string
}

function FeatureDot({ children }: FeatureDotProps) {
  return (
    <li className="flex items-start gap-2 text-sm leading-relaxed" style={{ color: 'var(--ink-700)' }}>
      <span
        aria-hidden="true"
        className="mt-1 w-1.5 h-1.5 rounded-full shrink-0 block"
        style={{ background: 'var(--moss-700)' }}
      />
      {children}
    </li>
  )
}

interface PlanColumnProps {
  plan: SharedPlan
  copy: typeof pricingCopy.plans[number]
  currency: Currency
  period: BillingPeriod
}

function PlanColumn({ plan, copy, currency, period }: PlanColumnProps) {
  // `resolvedCurrency` is what MUST be rendered — never the raw `currency`
  // prop. When `currency` has no row on this plan, getPlanPrice falls back
  // to USD; rendering the raw currency would label that USD amount with a
  // currency it isn't actually priced in.
  const { price, currency: resolvedCurrency } = getPlanPrice(plan, currency)
  return (
    <article
      className={[
        'flex flex-col gap-6 py-8 px-6',
      ].join(' ')}
      aria-label={`${copy.name} plan`}
    >
      {/* Badge */}
      <div>
        <PlanBadge plan={plan.id} />
      </div>

      {/* Plan name — Source Serif 4 */}
      <div>
        <h2
          className="text-2xl font-semibold leading-tight mb-2"
          style={{ color: 'var(--ink-900)' }}
        >
          {copy.name}
        </h2>
        <p className="text-sm leading-relaxed" style={{ color: 'var(--ink-700)' }}>
          {copy.tagline}
        </p>
      </div>

      {/* Price display — Source Serif 4 */}
      <div>
        <StandardPriceBlock
          price={price}
          currency={resolvedCurrency}
          period={period}
        />
      </div>

      {/* CTA */}
      <a
        href={copy.ctaHref}
        className={[
          'inline-block text-center text-sm font-medium py-2.5 px-5 rounded-md transition-colors',
          'focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--moss-700)] focus-visible:ring-offset-1',
          'bg-[var(--ink-900)] text-[var(--paper-200)] hover:bg-[var(--moss-700)]',
        ]
          .join(' ')}
      >
        {copy.cta}
      </a>

      {/* Feature list */}
      <ul className="flex flex-col gap-3 mt-2" aria-label={`${copy.name} features`}>
        {copy.features.map((feature) => (
          <FeatureDot key={feature}>{feature}</FeatureDot>
        ))}
      </ul>
    </article>
  )
}

// ---------------------------------------------------------------------------
// Price block
// ---------------------------------------------------------------------------

interface StandardPriceBlockProps {
  price: PlanPrice
  currency: Currency
  period: BillingPeriod
}

function StandardPriceBlock({ price, currency, period }: StandardPriceBlockProps) {
  const displayAmount = period === 'monthly' ? price.monthly : price.annualMonthlyEquivalent

  return (
    <div>
      <div className="flex items-baseline gap-1">
        <Money
          amount={displayAmount}
          currency={currency}
          showCents={false}
          className="text-4xl font-semibold"
          // Source Serif 4 applied via inline style — className alone won't
          // pick up the custom font variable in Tailwind v4 arbitrary mode.
        />
        <span className="text-sm" style={{ color: 'var(--ink-600)' }}>
          / mo
        </span>
      </div>
      {period === 'annual' && (
        // The equivalent above is rounded to whole units (showCents=false),
        // so for a plan whose annual total isn't evenly divisible by 12
        // (e.g. Starter USD: 18200/12 = 1516.67, rounded display $15) the
        // rounded /mo figure alone reads as a different, wrong price. The
        // exact billed total removes the ambiguity — mirrors
        // apps/onboarding/components/marketing/Pricing.tsx's annual line.
        <p className="text-xs mt-1" style={{ color: 'var(--ink-600)' }}>
          <Money amount={price.annual} currency={currency} showCents={false} /> billed annually
        </p>
      )}
    </div>
  )
}

// ---------------------------------------------------------------------------
// Main component
// ---------------------------------------------------------------------------

export function PricingClient({ currency, pricing }: PricingClientProps) {
  const [period, setPeriod] = useState<BillingPeriod>('annual')
  const plans = pricingCopy.plans
  // Page-level disclosure copy MUST use the currency actually resolved for
  // the plans below, not the raw `currency` prop — otherwise a visitor
  // whose currency has no row would read "Prices shown in THB." over
  // amounts that are actually in USD. Every priceable currency has a row on
  // every plan (see PRICEABLE_CURRENCIES), so any plan resolves the same
  // way; the first plan in the catalogue is used as the anchor.
  const resolvedPageCurrency = pricing.plans[0]
    ? getPlanPrice(pricing.plans[0], currency).currency
    : currency

  return (
    <div className="px-8 py-16 max-w-6xl mx-auto">
      {/* ── Page headline + intro ─────────────────────────────────────────── */}
      <header className="mb-12 max-w-2xl">
        <h1
          className="text-5xl font-semibold leading-tight mb-4"
          style={{ color: 'var(--ink-900)' }}
        >
          {pricingCopy.h1}
        </h1>
        <p
          className="text-base leading-relaxed"
          style={{ color: 'var(--ink-700)' }}
        >
          {pricingCopy.intro}
        </p>
      </header>

      {/* ── Billing toggle ───────────────────────────────────────────────── */}
      <section aria-label="Billing period selector" className="mb-10">
        <fieldset className="inline-flex items-center gap-1 p-1 rounded-md border border-[var(--hairline,var(--ink-100))]">
          <legend className="sr-only">{pricingCopy.toggle.label}</legend>

          <button
            type="button"
            role="radio"
            aria-checked={period === 'monthly'}
            onClick={() => setPeriod('monthly')}
            className={[
              'px-4 py-1.5 text-sm rounded-sm transition-colors',
              'focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--moss-700)]',
              period === 'monthly'
                ? 'bg-[var(--ink-900)] text-[var(--paper-200)]'
                : 'text-[var(--ink-700)] hover:text-[var(--ink-900)]',
            ].join(' ')}

          >
            {pricingCopy.toggle.monthly}
          </button>

          <button
            type="button"
            role="radio"
            aria-checked={period === 'annual'}
            onClick={() => setPeriod('annual')}
            className={[
              'px-4 py-1.5 text-sm rounded-sm transition-colors',
              'focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--moss-700)]',
              period === 'annual'
                ? 'bg-[var(--ink-900)] text-[var(--paper-200)]'
                : 'text-[var(--ink-700)] hover:text-[var(--ink-900)]',
            ].join(' ')}

          >
            {pricingCopy.toggle.annual}
          </button>
        </fieldset>
      </section>

      {/* ── Plan ─────────────────────────────────────────────────────────── */}
      <section
        aria-label="Pricing plans"
        className="max-w-md border border-[var(--hairline,var(--ink-100))] rounded-md overflow-hidden"
      >
        {pricing.plans
          .filter((plan) => plans.some((p) => p.id === plan.id))
          .map((plan) => (
            <PlanColumn
              key={plan.id}
              plan={plan}
              copy={plans.find((p) => p.id === plan.id)!}
              currency={currency}
              period={period}
            />
          ))}
      </section>

      {/* ── Talk to us ───────────────────────────────────────────────────── */}
      <p className="mt-8 text-sm" style={{ color: 'var(--ink-700)' }}>
        {pricingCopy.talkToUs.text}{' '}
        <a href={pricingCopy.talkToUs.ctaHref} className="underline">
          {pricingCopy.talkToUs.cta}
        </a>
        .
      </p>

      {/* ── Disclosures ──────────────────────────────────────────────────── */}
      <footer className="mt-12 pt-6 border-t border-[var(--hairline,var(--ink-100))]">
        <p
          className="text-xs"
          style={{ color: 'var(--ink-500)' }}
        >
          {pricingCopy.disclosureTemplate(resolvedPageCurrency)}
        </p>
      </footer>
    </div>
  )
}

export default PricingClient
