'use client'

import type { ReactNode } from 'react'
import { usePathname } from 'next/navigation'
import { useCurrentPlan } from '@/lib/api/subscription/hooks/useBilling'

const BILLING_PREFIX = '/settings/billing'

/**
 * Greys out every form control and button inside while the store is read-only,
 * except on the Billing pages where the merchant fixes it. Navigation stays
 * usable; the API's 402 gate remains the authority.
 */
export function ReadOnlyLock({ storeId, children }: { storeId: string; children: ReactNode }) {
  const { data: plan } = useCurrentPlan(storeId)
  const pathname = usePathname()
  const locked = plan?.billingGate.phase === 'read_only' && !pathname.startsWith(BILLING_PREFIX)
  if (!locked) return <>{children}</>
  return (
    <fieldset
      disabled
      data-testid="read-only-lock"
      className="m-0 min-w-0 border-0 p-0 [&_button]:cursor-not-allowed [&_button]:opacity-50 [&_input]:opacity-60"
    >
      {children}
    </fieldset>
  )
}
