/**
 * MaintenanceBanner (#1576): shown while the admin surface is in maintenance,
 * hidden otherwise and on any error (fail open).
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MAINTENANCE_DEFAULT_MESSAGE } from '@repo/ui/maintenance'
import { MaintenanceBanner, MAINTENANCE_PAUSED } from '@/components/shell/banners/MaintenanceBanner'

function renderWith(fetchImpl: () => Promise<Response>) {
  vi.stubGlobal('fetch', vi.fn(fetchImpl))
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MaintenanceBanner />
    </QueryClientProvider>,
  )
}

const state = (over: Record<string, unknown>) =>
  Promise.resolve(Response.json({ active: true, surfaces: ['admin'], message: null, ends_at: null, ...over }))

describe('MaintenanceBanner', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('shows the default copy and that changes are paused', async () => {
    renderWith(() => state({}))
    const banner = await screen.findByTestId('maintenance-banner')
    expect(banner).toHaveTextContent(MAINTENANCE_DEFAULT_MESSAGE)
    expect(banner).toHaveTextContent(MAINTENANCE_PAUSED)
  })

  it("shows the operator's message and a late notice past ends_at", async () => {
    renderWith(() => state({ message: 'Upgrading payments.', ends_at: '2020-01-01T00:00:00Z' }))
    const banner = await screen.findByTestId('maintenance-banner')
    expect(banner).toHaveTextContent('Upgrading payments.')
    expect(banner).toHaveTextContent('taking a little longer than expected')
  })

  it('is hidden when only another surface is closed', async () => {
    renderWith(() => state({ surfaces: ['storefront'] }))
    await new Promise((r) => setTimeout(r, 20))
    expect(screen.queryByTestId('maintenance-banner')).toBeNull()
  })

  it('is hidden when the check fails', async () => {
    renderWith(() => Promise.reject(new Error('down')))
    await new Promise((r) => setTimeout(r, 20))
    expect(screen.queryByTestId('maintenance-banner')).toBeNull()
  })
})
