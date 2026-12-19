'use client'

import { useState, type ReactNode } from 'react'
import Link from 'next/link'
import { useToast } from '@/components/feedback/Toaster'
import { ApiError, serverMessage } from '@/lib/api/client'
import { useOpenPortal, useStartKeepStore } from '@/lib/api/subscription/hooks/useBilling'
import type { CurrentPlan } from '@/lib/api/subscription/schemas/billing'
import { subscriptionCopy } from '@/lib/copy/subscription'
import { formatBillingDate } from '@/lib/format/date'

type Period = 'monthly' | 'annual'

interface KeepYourStoreCardProps {
  plan: CurrentPlan
  storeId: string
  storeName: string
}

const copy = subscriptionCopy.keepStore

const primaryButton =
  'inline-flex h-10 items-center rounded-md bg-[var(--ink-900)] px-5 text-sm font-medium text-white transition-colors hover:bg-[var(--ink-900)]/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--moss-700)] disabled:cursor-not-allowed disabled:opacity-60'
const textLink =
  'text-sm font-medium text-[var(--ink-900)] underline underline-offset-4 hover:text-[var(--moss-700)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--moss-700)] disabled:cursor-not-allowed disabled:opacity-60'

/** Minor units → localised currency, honouring zero-decimal currencies. */
function formatMinor(minor: number, currency: string): string {
  const fmt = new Intl.NumberFormat('en', { style: 'currency', currency: currency.toUpperCase() })
  const digits = fmt.resolvedOptions().maximumFractionDigits ?? 2
  return fmt.format(minor / 10 ** digits)
}

/** Whether KeepYourStoreCard renders for this plan; it then replaces PlanCard. */
export function showsKeepYourStore(plan: CurrentPlan): boolean {
  const isEnded = plan.status === 'expired' || plan.status === 'store_closed'
  const isTrial = plan.status === 'signup' || plan.status === 'trialing'
  const hasCard = plan.hasDefaultPaymentMethod && (isTrial || plan.status === 'active')
  return isEnded || hasCard || isTrial
}

/**
 * KeepYourStoreCard — the whole trial-to-paid decision at the top of
 * Settings → Billing: add a card (first charge deferred to trial end), or,
 * once a card is on file, a one-line summary with the few paying actions.
 */
export function KeepYourStoreCard({ plan, storeId, storeName }: KeepYourStoreCardProps) {
  const [period, setPeriod] = useState<Period>('annual')
  const startKeepStore = useStartKeepStore(storeId)
  const openPortal = useOpenPortal(storeId)
  const { toast } = useToast()

  const isEnded = plan.status === 'expired' || plan.status === 'store_closed'
  const isTrial = plan.status === 'signup' || plan.status === 'trialing'
  const hasCard = plan.hasDefaultPaymentMethod && (isTrial || plan.status === 'active')
  if (!showsKeepYourStore(plan)) return null

  const trialDate = formatBillingDate(plan.trialEndsAt)
  const prices = plan.keepStorePrices

  function handleAddCard() {
    startKeepStore.mutate(period, {
      onError: (err) => {
        const code = err instanceof ApiError ? err.code : ''
        toast.error(
          serverMessage(
            err,
            code === 'billing_currency_missing'
              ? copy.errorCurrencyMissing
              : code === 'not_eligible'
                ? copy.errorNotEligible
                : subscriptionCopy.banners.portalError,
          ),
        )
      },
    })
  }

  function handleChangeCard() {
    openPortal.mutate(undefined, {
      onError: (err) => toast.error(serverMessage(err, subscriptionCopy.banners.portalError)),
    })
  }

  let body: ReactNode
  if (!isEnded && hasCard) {
    const nextDate = isTrial ? trialDate : formatBillingDate(plan.periodEnd)
    const periodLabel =
      plan.subscriptionPeriod === 'annual'
        ? copy.periodAnnual
        : plan.subscriptionPeriod === 'monthly'
          ? copy.periodMonthly
          : null
    const card =
      plan.paymentMethodBrand && plan.paymentMethodLast4
        ? copy.cardEnding(plan.paymentMethodBrand, plan.paymentMethodLast4)
        : ''
    body = (
      <>
        <p className="mt-3 text-sm text-[var(--ink-900)]">{copy.summary(periodLabel, nextDate, card)}</p>
        <div className="mt-6 flex flex-wrap items-center gap-5">
          {/* Period unknown → no switch link rather than a guessed one. */}
          {plan.subscriptionPeriod && (
            <Link href="/settings/billing/plan-change" className={textLink}>
              {plan.subscriptionPeriod === 'annual' ? copy.switchToMonthly : copy.switchToAnnual}
            </Link>
          )}
          <button
            type="button"
            onClick={handleChangeCard}
            disabled={openPortal.isPending}
            aria-busy={openPortal.isPending}
            className={textLink}
          >
            {copy.changeCard}
          </button>
          <Link href="/settings/billing/cancel" className={textLink}>
            {copy.cancel}
          </Link>
        </div>
      </>
    )
  } else {
    const saving = prices ? prices.monthlyMinor * 12 - prices.annualMinor : 0
    body = (
      <>
        <p className="mt-1 text-sm text-[var(--ink-700)]">
          {isEnded ? copy.expiredLine(storeName) : copy.trialLine(trialDate, storeName)}
        </p>

        {prices && (
          <div className="mt-5 space-y-3">
            <div
              role="group"
              aria-label="Billing period"
              className="inline-flex rounded-md border border-[var(--hairline,var(--ink-100))] bg-[var(--background-elevated)] p-0.5"
            >
              {(['monthly', 'annual'] as Period[]).map((p) => {
                const isActive = period === p
                return (
                  <button
                    key={p}
                    type="button"
                    aria-pressed={isActive}
                    onClick={() => setPeriod(p)}
                    className={[
                      'rounded-sm px-4 py-1.5 text-sm font-medium transition-colors',
                      'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--moss-700)]',
                      isActive
                        ? 'bg-[var(--ink-900)] text-white'
                        : 'text-[var(--ink-700)] hover:text-[var(--ink-900)]',
                    ].join(' ')}
                  >
                    {p === 'monthly' ? copy.periodMonthly : copy.periodAnnual}
                    {p === 'annual' && saving > 0 && (
                      <span className="ml-2 text-xs opacity-80">
                        {copy.annualSaving(formatMinor(saving, prices.currency))}
                      </span>
                    )}
                  </button>
                )
              })}
            </div>
            <p data-testid="keep-store-price" className="text-sm text-[var(--ink-900)]">
              {period === 'monthly'
                ? copy.pricePerMonth(formatMinor(prices.monthlyMinor, prices.currency))
                : copy.pricePerYear(formatMinor(prices.annualMinor, prices.currency))}
            </p>
          </div>
        )}

        <div className="mt-6">
          <button
            type="button"
            onClick={handleAddCard}
            disabled={startKeepStore.isPending}
            aria-busy={startKeepStore.isPending}
            className={primaryButton}
          >
            {copy.addCard}
          </button>
          {!isEnded && trialDate && (
            <p className="mt-2 text-sm text-[var(--ink-700)]">{copy.noChargeUntil(trialDate)}</p>
          )}
          {isTrial && (
            <Link href="/settings/billing/cancel" className={`mt-4 inline-block ${textLink}`}>
              {copy.cancelTrial}
            </Link>
          )}
        </div>
      </>
    )
  }

  return (
    <section
      aria-labelledby="keep-store-heading"
      className="border-b border-[var(--hairline,var(--ink-100))] pb-10"
    >
      <h2
        id="keep-store-heading"
        className="font-serif text-2xl font-medium tracking-tight text-[var(--ink-900)]"
      >
        {copy.heading}
      </h2>
      {body}
      <p className="mt-6 text-sm text-[var(--ink-700)]">
        {copy.footerPrompt}{' '}
        <Link href="/settings/billing/pro-contact" className={textLink}>
          {copy.footerLink}
        </Link>
      </p>
    </section>
  )
}
