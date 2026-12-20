/**
 * TrialBanner: escalating free-period notice (amber → highlighted → red) for a
 * store with no payment method. The phase comes from the server's billing_gate.
 * Hidden on the Billing page, which is where the CTA leads. Only the first
 * (amber) phase can be dismissed, and only for the browser session.
 */
'use client'

import * as React from 'react'
import { usePathname } from 'next/navigation'
import { BannerShell } from './BannerShell'
import { useCurrentPlan } from '@/lib/api/subscription/hooks/useBilling'
import { gateNotice, gateTone } from '@/lib/subscription/billingGate'
import { subscriptionCopy } from '@/lib/copy/subscription'

const BILLING_PATH = '/settings/billing'
const DISMISSED_FLAG = 'm8_trial_banner_dismissed'
const DISMISS_EVENT = 'm8-trial-banner-dismissed'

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

function useTrialBanner(storeId: string) {
  const { data: plan } = useCurrentPlan(storeId)
  const pathname = usePathname()
  const dismissed = React.useSyncExternalStore(subscribe, readDismissed, () => false)

  const gate = plan?.billingGate
  const notice = gate ? gateNotice(gate) : null
  const tone = gate ? gateTone(gate) : null
  const canDismiss = gate?.phase === 'notice'
  const visible = notice !== null && tone !== null && pathname !== BILLING_PATH && !(canDismiss && dismissed)

  const dismiss = React.useCallback(() => {
    try {
      sessionStorage.setItem(DISMISSED_FLAG, '1')
    } catch {
      // storage blocked: dismissal just won't persist
    }
    window.dispatchEvent(new Event(DISMISS_EVENT))
  }, [])

  return { notice: visible ? notice : null, tone, canDismiss, dismiss, phase: gate?.phase }
}

/** True when TrialBanner would render. Used by BannerStack for priority. */
export function useTrialBannerActive(storeId: string): boolean {
  return useTrialBanner(storeId).notice !== null
}

export function TrialBanner({ storeId }: { storeId: string }) {
  const { notice, tone, canDismiss, dismiss, phase } = useTrialBanner(storeId)
  if (notice === null || tone === null) return null

  return (
    <div data-testid="trial-banner" data-phase={phase}>
      <BannerShell
        tone={tone}
        heading={notice.heading}
        body={notice.body}
        cta={{ label: subscriptionCopy.gate.cta, href: BILLING_PATH }}
        dismissible={canDismiss}
        onDismiss={dismiss}
      />
    </div>
  )
}
