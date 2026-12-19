/**
 * TrialBanner: slim "add a card" banner for the last 14 days of a trial
 * with no card on file. Hidden on the Billing page; dismiss lasts the session.
 */

import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { TrialBanner } from '@/components/shell/banners/TrialBanner'

const mockUseCurrentPlan = vi.fn()
const mockUsePathname = vi.fn()

vi.mock('@/lib/api/subscription/hooks/useBilling', () => ({
  useCurrentPlan: (...args: unknown[]) => mockUseCurrentPlan(...args),
}))
vi.mock('next/navigation', () => ({
  usePathname: () => mockUsePathname(),
}))

function plan(overrides: Record<string, unknown> = {}) {
  return {
    data: {
      status: 'trialing',
      daysRemainingInTrial: 14,
      hasDefaultPaymentMethod: false,
      ...overrides,
    },
  }
}

describe('TrialBanner', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    mockUsePathname.mockReturnValue('/products')
  })

  it('shows at 14 days with the exact copy and a link to billing', () => {
    mockUseCurrentPlan.mockReturnValue(plan())
    render(<TrialBanner storeId="s1" />)
    expect(screen.getByTestId('trial-banner')).toHaveTextContent(
      'Your trial ends in 14 days. Add a card to keep your store.',
    )
    expect(screen.getByRole('link')).toHaveAttribute('href', '/settings/billing')
  })

  it('uses "1 day" at one day left', () => {
    mockUseCurrentPlan.mockReturnValue(plan({ daysRemainingInTrial: 1 }))
    render(<TrialBanner storeId="s1" />)
    expect(screen.getByTestId('trial-banner')).toHaveTextContent(
      'Your trial ends in 1 day. Add a card to keep your store.',
    )
  })

  it('is hidden at 15 days', () => {
    mockUseCurrentPlan.mockReturnValue(plan({ daysRemainingInTrial: 15 }))
    const { container } = render(<TrialBanner storeId="s1" />)
    expect(container).toBeEmptyDOMElement()
  })

  it('is hidden when a card is on file', () => {
    mockUseCurrentPlan.mockReturnValue(plan({ hasDefaultPaymentMethod: true }))
    const { container } = render(<TrialBanner storeId="s1" />)
    expect(container).toBeEmptyDOMElement()
  })

  it('is hidden when not trialing or days are unknown', () => {
    mockUseCurrentPlan.mockReturnValue(plan({ status: 'active' }))
    expect(render(<TrialBanner storeId="s1" />).container).toBeEmptyDOMElement()
    mockUseCurrentPlan.mockReturnValue(plan({ daysRemainingInTrial: null }))
    expect(render(<TrialBanner storeId="s1" />).container).toBeEmptyDOMElement()
  })

  it('is hidden on the Billing page', () => {
    mockUsePathname.mockReturnValue('/settings/billing')
    mockUseCurrentPlan.mockReturnValue(plan())
    const { container } = render(<TrialBanner storeId="s1" />)
    expect(container).toBeEmptyDOMElement()
  })

  it('never mentions Pro', () => {
    mockUseCurrentPlan.mockReturnValue(plan())
    render(<TrialBanner storeId="s1" />)
    expect(screen.getByTestId('trial-banner').textContent).not.toMatch(/\bpro\b/i)
  })

  it('dismiss button is labelled, hides the banner and stays hidden this session', async () => {
    mockUseCurrentPlan.mockReturnValue(plan())
    const { container, unmount } = render(<TrialBanner storeId="s1" />)
    await userEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(container).toBeEmptyDOMElement()
    expect(sessionStorage.getItem('m8_trial_banner_dismissed')).toBe('1')
    unmount()
    const again = render(<TrialBanner storeId="s1" />)
    expect(again.container).toBeEmptyDOMElement()
  })
})
