import { formatBillingDate } from '@/lib/format/date'
import { subscriptionCopy } from '@/lib/copy/subscription'
import type { BillingGate } from '@/lib/api/subscription/schemas/billing'

export type GateTone = 'warning' | 'highlight' | 'danger'

const TONE: Record<BillingGate['phase'], GateTone | null> = {
  ok: null,
  notice: 'warning',
  warning: 'highlight',
  urgent: 'danger',
  read_only: 'danger',
}

export const gateTone = (gate: BillingGate): GateTone | null => TONE[gate.phase]

/** Pre-expiry notice text; read_only is explained by ReadOnlyBanner instead. */
export function gateNotice(gate: BillingGate): { heading: string; body: string } | null {
  const copy = subscriptionCopy.gate
  switch (gate.phase) {
    case 'notice':
      return { heading: copy.notice.heading(gate.days_left), body: copy.notice.body }
    case 'warning':
      return { heading: copy.warning.heading(gate.days_left), body: copy.warning.body }
    case 'urgent':
      return {
        heading: copy.urgent.heading(gate.days_left),
        body: copy.urgent.body(gate.ends_at ? formatBillingDate(gate.ends_at) : null),
      }
    default:
      return null
  }
}
