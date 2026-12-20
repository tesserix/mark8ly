import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import { BillingGateFooter } from '@/components/shell/BillingGateFooter'
import { ReadOnlyLock } from '@/components/shell/ReadOnlyLock'

const mockUseCurrentPlan = vi.fn()
const mockUsePathname = vi.fn()
vi.mock('@/lib/api/subscription/hooks/useBilling', () => ({
  useCurrentPlan: (...a: unknown[]) => mockUseCurrentPlan(...a),
}))
vi.mock('next/navigation', () => ({ usePathname: () => mockUsePathname() }))

const gate = (phase: string, days_left = 0) => ({ phase, days_left, accepts_orders: phase !== 'read_only' })
const plan = (phase: string, days = 0) => mockUseCurrentPlan.mockReturnValue({ data: { billingGate: gate(phase, days) } })

beforeEach(() => {
  vi.clearAllMocks()
  mockUsePathname.mockReturnValue('/products')
})

describe('BillingGateFooter', () => {
  it.each([
    ['notice', 14],
    ['warning', 7],
    ['urgent', 3],
    ['read_only', 0],
  ])('shows for phase %s with a billing link', (phase, days) => {
    plan(phase, days)
    render(<BillingGateFooter storeId="s1" />)
    expect(screen.getByTestId('billing-gate-footer')).toHaveAttribute('data-phase', phase)
    expect(screen.getByRole('link', { name: 'Set up payment' })).toHaveAttribute('href', '/settings/billing')
  })

  it('is absent when nothing is due or the plan has not loaded', () => {
    plan('ok')
    expect(render(<BillingGateFooter storeId="s1" />).container).toBeEmptyDOMElement()
    mockUseCurrentPlan.mockReturnValue({ data: undefined })
    expect(render(<BillingGateFooter storeId="s1" />).container).toBeEmptyDOMElement()
  })
})

describe('ReadOnlyLock', () => {
  const ui = () => (
    <ReadOnlyLock storeId="s1">
      <button>Save product</button>
    </ReadOnlyLock>
  )

  it('disables controls while read-only', () => {
    plan('read_only')
    render(ui())
    expect(screen.getByRole('button', { name: 'Save product' })).toBeDisabled()
  })

  it('leaves the Billing pages usable so the merchant can pay', () => {
    plan('read_only')
    mockUsePathname.mockReturnValue('/settings/billing')
    render(ui())
    expect(screen.getByRole('button', { name: 'Save product' })).toBeEnabled()
  })

  it.each(['ok', 'notice', 'warning', 'urgent'])('does not lock during phase %s', (phase) => {
    plan(phase, 3)
    render(ui())
    expect(screen.getByRole('button', { name: 'Save product' })).toBeEnabled()
  })
})
