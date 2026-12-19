/**
 * TrialBanner: slim nudge for the last 14 days of a trial with no card on file.
 *
 * Replaces the old 90-day milestone banner (day60/75/85 + Stripe portal CTA).
 * Links to the Billing page's "Keep your store" card, so it is hidden there.
 * Dismissal lasts the browser session (sessionStorage).
 */
'use client'

import * as React from 'react'
import Link from 'next/link'
import { usePathname } from 'next/navigation'
import { useCurrentPlan } from '@/lib/api/subscription/hooks/useBilling'
import { subscriptionCopy } from '@/lib/copy/subscription'

const BILLING_PATH = '/settings/billing'
const DISMISSED_FLAG = 'm8_trial_banner_dismissed'
const DISMISS_EVENT = 'm8-trial-banner-dismissed'
const WINDOW_DAYS = 14

function readDismissed(): boolean {
  try {
    return sessionStorage.getItem(DISMISSED_FLAG) === '1'
  } catch {
    return false
  }
}

function subscribe(cb: () => void) {
  window.addEventListener(DISMISS_EVENT, cb)
  return () => window.removeEventListener(DISMISS_EVENT, cb)
}

function useTrialBanner(storeId: string): { days: number | null; dismiss: () => void } {
  const { data: plan } = useCurrentPlan(storeId)
  const pathname = usePathname()
  const dismissed = React.useSyncExternalStore(subscribe, readDismissed, () => false)

  const days = plan?.daysRemainingInTrial ?? null
  const show =
    plan?.status === 'trialing' &&
    !plan.hasDefaultPaymentMethod &&
    days !== null &&
    days <= WINDOW_DAYS &&
    !dismissed &&
    pathname !== BILLING_PATH

  const dismiss = React.useCallback(() => {
    try {
      sessionStorage.setItem(DISMISSED_FLAG, '1')
    } catch {
      // storage blocked: dismissal just won't persist
    }
    window.dispatchEvent(new Event(DISMISS_EVENT))
  }, [])

  return { days: show ? days : null, dismiss }
}

/** True when TrialBanner would render. Used by BannerStack for priority. */
export function useTrialBannerActive(storeId: string): boolean {
  return useTrialBanner(storeId).days !== null
}

export function TrialBanner({ storeId }: { storeId: string }) {
  const { days, dismiss } = useTrialBanner(storeId)
  if (days === null) return null

  return (
    <div
      data-testid="trial-banner"
      role="status"
      className="flex w-full items-center justify-between gap-4 border-b border-b-[var(--hairline)] bg-[var(--paper-200)] px-4 py-2 text-sm text-[var(--ink-700)] sm:px-6 lg:px-8"
    >
      <p>
        {subscriptionCopy.trial.banner.text(days)}{' '}
        <Link
          href={BILLING_PATH}
          className="font-medium text-[var(--moss-700)] underline underline-offset-2 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--moss-700)]"
        >
          {subscriptionCopy.trial.banner.cta}
        </Link>
      </p>
      <button
        type="button"
        aria-label="Dismiss"
        onClick={dismiss}
        className="shrink-0 text-[var(--ink-700)] hover:text-[var(--ink-900)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--moss-700)]"
      >
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
          <path d="M12 4L4 12M4 4l8 8" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
        </svg>
      </button>
    </div>
  )
}
