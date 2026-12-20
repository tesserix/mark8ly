/**
 * KeepYourStoreCard — the trial-to-paid card at the top of Settings → Billing.
 *
 * startKeepStore is mocked at the API module; the real useStartKeepStore
 * hook runs inside a QueryClientProvider so the call path is exercised.
 */

import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'

const mockToastError = vi.fn()
vi.mock('@/components/feedback/Toaster', () => ({
  useToast: () => ({ toast: { success: vi.fn(), error: mockToastError } }),
}))

const mockStartKeepStore = vi.fn()
const mockOpenPortal = vi.fn()
vi.mock('@/lib/api/subscription/billing', () => ({
  startKeepStore: (...args: unknown[]) => mockStartKeepStore(...args),
  openPortal: (...args: unknown[]) => mockOpenPortal(...args),
  getSubscription: vi.fn(),
  listInvoices: vi.fn(),
}))

import { KeepYourStoreCard, showsKeepYourStore } from '@/app/(admin)/settings/billing/KeepYourStoreCard'
import { ApiError } from '@/lib/api/client'
import type { CurrentPlan } from '@/lib/api/subscription/schemas/billing'

function makePlan(overrides: Partial<CurrentPlan> = {}): CurrentPlan {
  return {
    id: 'sub_1',
    storeId: 'store_1',
    plan: 'studio',
    status: 'trialing',
    periodStart: null,
    periodEnd: null,
    cancelAtPeriodEnd: false,
    billingCurrency: 'USD',
    addOns: [],
    createdAt: '2026-10-01T00:00:00Z',
    trialEndsAt: '2027-01-15T00:00:00Z',
    daysRemainingInTrial: 27,
    trialCTA: 'add_card',
    hasDefaultPaymentMethod: false,
    nextInvoiceAmountMinor: null,
    paymentMethodType: null,
    paymentMethodBrand: null,
    paymentMethodLast4: null,
    featureLimits: {},
    minPlanForFeature: {},
    whiteLabelApp: null,
    keepStorePrices: { currency: 'usd', monthlyMinor: 2900, annualMinor: 29000 },
    subscriptionPeriod: null,
    ...overrides,
  }
}

function renderCard(plan: CurrentPlan) {
  const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>{children}</QueryClientProvider>
  )
  return render(<KeepYourStoreCard plan={plan} storeId="store_1" storeName="Fern & Co" />, { wrapper })
}

beforeEach(() => {
  mockToastError.mockReset()
  mockStartKeepStore.mockReset()
  mockStartKeepStore.mockReturnValue(new Promise(() => {}))
})

describe('KeepYourStoreCard — trial, no card', () => {
  it('shows the trial copy, Add card and the no-charge line', () => {
    renderCard(makePlan())
    expect(screen.getByRole('heading', { name: 'Keep your store after your trial' })).toBeInTheDocument()
    expect(
      screen.getByText('Your trial ends on 15 January 2027. Add a card to keep Fern & Co running.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Add card' })).toBeInTheDocument()
    expect(screen.getByText("You won't be charged until 15 January 2027.")).toBeInTheDocument()
  })

  it('defaults to Annual and toggling switches the shown price', () => {
    renderCard(makePlan())
    expect(screen.getByRole('button', { name: /Annual/ })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByTestId('keep-store-price')).toHaveTextContent('$290.00 a year')
    fireEvent.click(screen.getByRole('button', { name: 'Monthly' }))
    expect(screen.getByTestId('keep-store-price')).toHaveTextContent('$29.00 a month')
  })

  it('shows the annual saving on the Annual option', () => {
    renderCard(makePlan())
    // 2900 * 12 - 29000 = 5800 minor units
    expect(screen.getByRole('button', { name: /Annual/ })).toHaveTextContent('Save $58.00')
  })

  it('Add card starts keep-store with annual by default', async () => {
    renderCard(makePlan())
    fireEvent.click(screen.getByRole('button', { name: 'Add card' }))
    await waitFor(() => expect(mockStartKeepStore).toHaveBeenCalledWith('store_1', 'annual'))
  })

  it('Add card sends monthly after switching', async () => {
    renderCard(makePlan())
    fireEvent.click(screen.getByRole('button', { name: 'Monthly' }))
    fireEvent.click(screen.getByRole('button', { name: 'Add card' }))
    await waitFor(() => expect(mockStartKeepStore).toHaveBeenCalledWith('store_1', 'monthly'))
  })

  it('keeps the button working when prices are unavailable, hiding the toggle', async () => {
    renderCard(makePlan({ keepStorePrices: null }))
    expect(screen.queryByRole('button', { name: 'Monthly' })).not.toBeInTheDocument()
    expect(screen.queryByTestId('keep-store-price')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Add card' }))
    await waitFor(() => expect(mockStartKeepStore).toHaveBeenCalledWith('store_1', 'annual'))
  })

  it.each([
    ['billing_currency_missing', "We couldn't find your billing currency. Contact support and we'll set it up."],
    ['not_eligible', 'Your plan is already active.'],
    ['something_else', "Couldn't open billing"],
  ])('a %s error shows plain copy', async (code, message) => {
    mockStartKeepStore.mockRejectedValue(new ApiError(code, code === 'something_else' ? 500 : 409))
    renderCard(makePlan())
    fireEvent.click(screen.getByRole('button', { name: 'Add card' }))
    await waitFor(() => expect(mockToastError).toHaveBeenCalledWith(message))
  })

  it("shows the server's message when the response carries one (#1436)", async () => {
    mockStartKeepStore.mockRejectedValue(
      new ApiError('billing_writes_disabled', 503, 'Subscription changes are temporarily unavailable.'),
    )
    renderCard(makePlan())
    fireEvent.click(screen.getByRole('button', { name: 'Add card' }))
    await waitFor(() =>
      expect(mockToastError).toHaveBeenCalledWith('Subscription changes are temporarily unavailable.'),
    )
  })

  it('offers a small Cancel trial link to a trialing store without a card (#1436)', () => {
    renderCard(makePlan())
    expect(screen.getByRole('link', { name: 'Cancel trial' })).toHaveAttribute('href', '/settings/billing/cancel')
  })
})

describe('showsKeepYourStore (#1436)', () => {
  it.each([
    [{}, true],
    [{ status: 'expired' }, true],
    [{ status: 'active', hasDefaultPaymentMethod: true }, true],
    [{ status: 'active', hasDefaultPaymentMethod: false }, false],
    [{ status: 'cancel_scheduled', hasDefaultPaymentMethod: true }, false],
    [{ status: 'cancel_scheduled', hasDefaultPaymentMethod: false, cancelAtPeriodEnd: true }, false],
  ] as [Partial<CurrentPlan>, boolean][])('%o -> %s', (overrides, want) => {
    expect(showsKeepYourStore(makePlan(overrides))).toBe(want)
  })

  // The API refuses keep-store with restore_first for a scheduled
  // cancellation; the card must not offer "Add card" there at all.
  it('renders nothing for a cancelled trial without a card', () => {
    const { container } = renderCard(makePlan({ status: 'cancel_scheduled', cancelAtPeriodEnd: true }))
    expect(container).toBeEmptyDOMElement()
  })
})

describe('KeepYourStoreCard — trial ended', () => {
  it.each(['expired', 'store_closed'])('%s shows the reopen copy without the no-charge line', (status) => {
    renderCard(makePlan({ status, trialEndsAt: null }))
    expect(screen.getByText('Your trial has ended. Add a card to reopen Fern & Co.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Add card' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Monthly' })).toBeInTheDocument()
    expect(screen.queryByText(/won't be charged/)).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Cancel trial' })).not.toBeInTheDocument()
  })
})

describe('KeepYourStoreCard — card on file', () => {
  const withCard = {
    hasDefaultPaymentMethod: true,
    paymentMethodType: 'card' as const,
    paymentMethodBrand: 'visa',
    paymentMethodLast4: '4242',
    subscriptionPeriod: 'annual' as const,
  }

  it('trialing: summary uses the trial end as the next payment', () => {
    renderCard(makePlan(withCard))
    expect(
      screen.getByText('Studio · Annual · next payment 15 January 2027 · Visa ending 4242'),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Add card' })).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Switch to monthly' })).toHaveAttribute(
      'href',
      '/settings/billing/plan-change',
    )
    expect(screen.getByRole('button', { name: 'Change card' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Cancel' })).toHaveAttribute('href', '/settings/billing/cancel')
  })

  it('active monthly: summary uses the period end and offers annual', () => {
    renderCard(
      makePlan({
        ...withCard,
        status: 'active',
        trialEndsAt: null,
        periodEnd: '2027-02-01T00:00:00Z',
        subscriptionPeriod: 'monthly',
      }),
    )
    expect(
      screen.getByText('Studio · Monthly · next payment 1 February 2027 · Visa ending 4242'),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Switch to annual' })).toBeInTheDocument()
  })

  it('hides the next-payment segment when there is no date', () => {
    renderCard(makePlan({ ...withCard, trialEndsAt: null }))
    expect(screen.getByText('Studio · Annual · Visa ending 4242')).toBeInTheDocument()
    expect(screen.queryByText(/next payment/)).not.toBeInTheDocument()
  })

  it('Change card opens the billing portal', async () => {
    mockOpenPortal.mockReturnValue(new Promise(() => {}))
    renderCard(makePlan(withCard))
    fireEvent.click(screen.getByRole('button', { name: 'Change card' }))
    await waitFor(() => expect(mockOpenPortal).toHaveBeenCalledWith('store_1'))
  })
})

describe('KeepYourStoreCard — every state', () => {
  const states: Array<[string, Partial<CurrentPlan>]> = [
    ['trial', {}],
    ['expired', { status: 'expired' }],
    ['card on file', { hasDefaultPaymentMethod: true, paymentMethodBrand: 'visa', paymentMethodLast4: '4242' }],
  ]

  it.each(states)('%s: shows the Talk to us footer and never says "Pro"', (_name, overrides) => {
    const { container } = renderCard(makePlan(overrides))
    const footer = screen.getByRole('link', { name: /Talk to us/ })
    expect(footer).toHaveAttribute('href', '/settings/billing/pro-contact')
    expect(container.textContent).toContain('Need more stores or a custom setup? Talk to us')
    expect(container.textContent).not.toMatch(/\bPro\b/)
  })
})
