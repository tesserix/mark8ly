/**
 * TrialBanner: escalating free-period notice driven by the server's billing_gate phase.
 * Hidden on the Billing page; only the first (amber) phase is dismissible, per session.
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

function withGate(phase: string, days_left: number, ends_at?: string) {
  mockUseCurrentPlan.mockReturnValue({
    data: { billingGate: { phase, days_left, ends_at, accepts_orders: phase !== 'read_only' } },
  })
}

const tone = (c: HTMLElement) => c.querySelector('[data-testid="banner-shell"]')?.getAttribute('data-tone')

describe('TrialBanner', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    mockUsePathname.mockReturnValue('/products')
  })

  it('is amber at the 14-day notice and links to billing', () => {
    withGate('notice', 14)
    const { container } = render(<TrialBanner storeId="s1" />)
    expect(screen.getByTestId('trial-banner')).toHaveTextContent('Your free period ends in 14 days')
    expect(tone(container)).toBe('warning')
    expect(screen.getByRole('link', { name: 'Set up payment' })).toHaveAttribute('href', '/settings/billing')
  })

  it('switches to the highlighted tone at one week', () => {
    withGate('warning', 7)
    const { container } = render(<TrialBanner storeId="s1" />)
    expect(screen.getByTestId('trial-banner')).toHaveTextContent('7 days left')
    expect(tone(container)).toBe('highlight')
  })

  it('turns red at three days and names the read-only date and the order impact', () => {
    withGate('urgent', 3, '2027-01-02T00:00:00Z')
    const { container } = render(<TrialBanner storeId="s1" />)
    const text = screen.getByTestId('trial-banner').textContent ?? ''
    expect(tone(container)).toBe('danger')
    expect(text).toContain('read-only in 3 days')
    expect(text).toContain('2 January 2027')
    expect(text).toContain('customers will not be able to place orders')
  })

  it('says tomorrow at one day left', () => {
    withGate('urgent', 1)
    render(<TrialBanner storeId="s1" />)
    expect(screen.getByTestId('trial-banner')).toHaveTextContent('read-only tomorrow')
  })

  it.each(['ok', 'read_only'])('renders nothing for phase %s', (phase) => {
    withGate(phase, 0)
    expect(render(<TrialBanner storeId="s1" />).container).toBeEmptyDOMElement()
  })

  it('renders nothing while the plan is loading', () => {
    mockUseCurrentPlan.mockReturnValue({ data: undefined })
    expect(render(<TrialBanner storeId="s1" />).container).toBeEmptyDOMElement()
  })

  it('is hidden on the Billing page', () => {
    mockUsePathname.mockReturnValue('/settings/billing')
    withGate('notice', 10)
    expect(render(<TrialBanner storeId="s1" />).container).toBeEmptyDOMElement()
  })

  it('the amber notice can be dismissed for the session', async () => {
    withGate('notice', 12)
    const { container, unmount } = render(<TrialBanner storeId="s1" />)
    await userEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(container).toBeEmptyDOMElement()
    unmount()
    expect(render(<TrialBanner storeId="s1" />).container).toBeEmptyDOMElement()
  })

  it('the highlighted and red phases cannot be dismissed, even after an earlier dismissal', () => {
    sessionStorage.setItem('m8_trial_banner_dismissed', '1')
    for (const phase of ['warning', 'urgent']) {
      withGate(phase, 3)
      const { unmount } = render(<TrialBanner storeId="s1" />)
      expect(screen.getByTestId('trial-banner')).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: 'Dismiss' })).toBeNull()
      unmount()
    }
  })
})
