'use client'

import Link from 'next/link'
import { useCurrentPlan } from '@/lib/api/subscription/hooks/useBilling'
import { gateNotice, gateTone, type GateTone } from '@/lib/subscription/billingGate'
import { subscriptionCopy } from '@/lib/copy/subscription'

const BILLING_PATH = '/settings/billing'

const TONE_CLASS: Record<GateTone, string> = {
  warning: 'border-t-[var(--warning)] bg-[color:var(--warning)]/[0.10]',
  highlight: 'border-t-[var(--warning)] bg-[color:var(--warning)]/[0.22] font-medium',
  danger: 'border-t-[var(--danger)] bg-[color:var(--danger)]/[0.10] font-medium',
}

/** Persistent footer reminder, same server phase as the top banner, never dismissible. */
export function BillingGateFooter({ storeId }: { storeId: string }) {
  const { data: plan } = useCurrentPlan(storeId)
  const gate = plan?.billingGate
  const tone = gate ? gateTone(gate) : null
  if (!gate || !tone) return null

  const message =
    gate.phase === 'read_only'
      ? subscriptionCopy.banners.readOnly.expired.heading
      : (gateNotice(gate)?.heading ?? '')

  return (
    <footer
      data-testid="billing-gate-footer"
      data-phase={gate.phase}
      className={`flex flex-wrap items-center justify-between gap-2 border-t-[3px] px-4 py-2 text-sm text-[var(--ink-900)] sm:px-6 lg:px-8 ${TONE_CLASS[tone]}`}
    >
      <span>{message}</span>
      <Link
        href={BILLING_PATH}
        className="text-[var(--moss-700)] underline underline-offset-2 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--moss-700)]"
      >
        {subscriptionCopy.gate.footerCta}
      </Link>
    </footer>
  )
}
