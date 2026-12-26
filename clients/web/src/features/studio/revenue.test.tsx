import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { productId, readiness, studioProduct } from '../../test/mocks/fixtures'
import { publicSettings, signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const stripe = {
  kind: 'stripe', externalRef: 'acct_1AbC', connectedAt: '2026-11-20T00:00:00Z', lastSyncedAt: '2026-11-24T08:00:00Z',
  syncStatus: 'idle', syncNote: '', disconnectedAt: null, promptDisconnect: false,
}
const range = {
  lowCents: 9_600_000, midCents: 12_000_000, highCents: 15_000_000, verified: true,
  factors: [{ label: 'Low churn', delta: 0.4 }],
}

function open(product: Record<string, unknown>, query = '') {
  server.use(signedIn, http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product })))
  renderApp(`/studio/listings/${productId}${query}`)
}

async function openSources() {
  await userEvent.click(await screen.findByRole('button', { name: 'Edit connected sources' }))
  return screen.getByRole('region', { name: 'Connected sources' })
}

afterEach(() => vi.restoreAllMocks())

describe('Stripe connection in Studio', () => {
  it('starts the read-only connection from the checklist', async () => {
    const assign = vi.fn()
    vi.spyOn(window, 'location', 'get').mockReturnValue({ ...window.location, assign } as unknown as Location)
    let called = 0
    server.use(
      http.post('*/api/v1/studio/products/:id/sources/stripe/connect', () => {
        called++
        return HttpResponse.json({ url: 'https://connect.stripe.com/oauth/authorize?scope=read_only&state=x' })
      }),
    )
    open(studioProduct({ readiness: readiness([]), sources: [] }))
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Connect Stripe' }))
    await waitFor(() => expect(called).toBe(1))
    await waitFor(() => expect(assign).toHaveBeenCalledWith(expect.stringContaining('connect.stripe.com')))
  })

  it('shows sync state, warns about an MRR mismatch and disconnects', async () => {
    let deleted = 0
    server.use(
      http.delete('*/api/v1/studio/products/:id/sources/stripe', () => {
        deleted++
        return HttpResponse.json({ product: studioProduct({ sources: [{ ...stripe, disconnectedAt: '2026-11-24T09:00:00Z' }] }) })
      }),
    )
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const product = studioProduct({
      sources: [{ ...stripe, syncStatus: 'syncing', lastSyncedAt: null }],
    })
    ;(product.stats as Record<string, unknown>).discrepancy = { selfReportedMrrCents: 100_000, connectorMrrCents: 80_000, diffBps: 2500 }
    open(product)
    const sources = await openSources()
    expect(within(sources).getByText(/acct_1AbC · Syncing…/)).toBeInTheDocument()
    expect(within(sources).getByRole('alert')).toHaveTextContent('differs from Stripe')
    expect(within(sources).getByRole('alert')).toHaveTextContent('25%')

    const user = userEvent.setup()
    await user.click(within(sources).getByRole('button', { name: 'Disconnect' }))
    await waitFor(() => expect(deleted).toBe(1))
    expect(await within(sources).findByText(/Disconnected/)).toBeInTheDocument()
    expect(within(sources).getByRole('button', { name: 'Reconnect' })).toBeInTheDocument()
  })

  it('shows the last sync time, and prompts after the sale', async () => {
    open(studioProduct({ sources: [{ ...stripe, promptDisconnect: true }] }))
    const sources = await openSources()
    expect(within(sources).getByText(/Last synced/)).toBeInTheDocument()
    expect(within(sources).getByRole('note')).toHaveTextContent('never receives your access')
  })

  it('opens the sources row when returning from Stripe', async () => {
    open(studioProduct({ sources: [stripe] }), '?stripe=connected')
    const sources = await screen.findByRole('region', { name: 'Connected sources' })
    expect(await within(sources).findByRole('status')).toHaveTextContent('Stripe is connected')
  })

  it('takes a pasted read-only key when Stripe’s consent page is not set up', async () => {
    let sent: unknown
    server.use(
      http.get('*/api/v1/settings', async () => HttpResponse.json({ ...publicSettings, stripeConnect: false })),
      http.post('*/api/v1/studio/products/:id/sources/stripe/api-key', async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json({ product: studioProduct({ sources: [stripe] }) })
      }),
    )
    open(studioProduct({ readiness: readiness([]), sources: [] }))
    const sources = await openSources()
    const user = userEvent.setup()
    await user.click(await within(sources).findByRole('button', { name: 'Connect Stripe' }))
    const link = new URL(within(sources).getByRole('link', { name: 'Create a read-only key in Stripe' }).getAttribute('href') ?? '')
    expect(link.origin + link.pathname).toBe('https://dashboard.stripe.com/apikeys/create')
    // Only reads: this link must never ask a seller for write access.
    expect(link.searchParams.getAll('permissions[]')).toEqual(['rak_subscription_read', 'rak_invoice_read', 'rak_charge_read'])
    await user.type(within(sources).getByLabelText('Stripe API key'), 'rk_live_secret')
    await user.click(within(sources).getByRole('button', { name: 'Save key' }))
    await waitFor(() => expect(sent).toEqual({ apiKey: 'rk_live_secret' }))
    expect(await within(sources).findByText(/Read-only API key · Last synced/)).toBeInTheDocument()
  })

  it('opens every provider from the optional checklist step', async () => {
    server.use(
      http.get('*/api/v1/settings', async () => HttpResponse.json({ ...publicSettings, stripeConnect: false })),
    )
    const items = readiness(['verify_domain', 'accounts', 'listing_copy', 'asking_price', 'handover_terms']).map((i) =>
      i.key === 'verify_revenue' ? { ...i, optional: true } : i)
    open(studioProduct({ readiness: items, sources: [] }))
    expect(await screen.findByRole('button', { name: 'List for sale' })).toBeEnabled()
    await userEvent.click(await screen.findByRole('button', { name: 'Connect', description: /Verify revenue \(optional\)/ }))
    for (const name of ['Stripe', 'Paddle', 'Lemon Squeezy', 'Dodo Payments']) {
      expect(screen.getByRole('button', { name: `Connect ${name}` })).toBeInTheDocument()
    }
  })

  it('still lets a connected seller disconnect Stripe while it is not set up', async () => {
    server.use(
      http.get('*/api/v1/settings', async () => HttpResponse.json({ ...publicSettings, stripeConnect: false })),
    )
    open(studioProduct({ sources: [stripe] }))
    const sources = await openSources()
    expect(within(sources).getByText('Stripe')).toBeInTheDocument()
    expect(within(sources).getByRole('button', { name: 'Disconnect' })).toBeInTheDocument()
  })

  it('lets a business with revenue publish without verifying it', async () => {
    const items = readiness(['verify_domain', 'accounts', 'listing_copy', 'asking_price', 'handover_terms']).map((i) =>
      i.key === 'verify_revenue' ? { ...i, optional: true } : i)
    open(studioProduct({ readiness: items, sources: [] }))
    expect(await screen.findByText('Verify revenue (optional)')).toBeInTheDocument()
    expect(screen.getByText('5 / 5 done')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'List for sale' })).toBeEnabled()
  })

  it('recommends connecting a revenue source without requiring it', async () => {
    const items = [...readiness(['verify_domain', 'accounts', 'listing_copy', 'asking_price', 'handover_terms']), {
      key: 'connect_revenue_source', done: false, detail: 'Recommended', optional: true,
    }].filter((i) => i.key !== 'verify_revenue')
    open(studioProduct({ stage: 'pre_revenue', column: 'pre_revenue', readiness: items, sources: [] }))
    expect(await screen.findByText('Connect a revenue source (recommended)')).toBeInTheDocument()
    expect(screen.getByText('5 / 5 done')).toBeInTheDocument()
    expect(screen.getByText('Ready to go')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'List for sale' })).toBeEnabled()
  })
})

describe('suggested price', () => {
  it('shows the range and its main factors', async () => {
    open(studioProduct({ suggestedRange: range }))
    const box = await screen.findByTestId('suggested-range')
    expect(box).toHaveTextContent('Suggested range: $96,000–$150,000')
    expect(box).toHaveTextContent('Low churn')
    expect(box).toHaveTextContent('verified')
    expect(within(box).queryByRole('note')).not.toBeInTheDocument()
  })

  it('warns when the asking price is above the range', async () => {
    const product = studioProduct({ suggestedRange: range })
    ;(product.listing as Record<string, unknown>).askingPriceCents = 20_000_000
    open(product)
    const box = await screen.findByTestId('suggested-range')
    expect(within(box).getByRole('note')).toHaveTextContent('above this range')
  })

  it('shows nothing without revenue', async () => {
    open(studioProduct({ suggestedRange: null }))
    await screen.findByRole('heading', { name: 'Price & format' })
    expect(screen.queryByTestId('suggested-range')).not.toBeInTheDocument()
  })
})

describe('Paddle, Lemon Squeezy and Dodo Payments connections in Studio', () => {
  const paddle = {
    kind: 'paddle', externalRef: 'key_ab12', connectedAt: '2026-11-20T00:00:00Z', lastSyncedAt: '2026-11-24T08:00:00Z',
    syncStatus: 'idle', syncNote: '', disconnectedAt: null, promptDisconnect: false,
  }

  it('sends the pasted key once, clears the box and shows the connection', async () => {
    let sent: unknown
    server.use(
      http.post('*/api/v1/studio/products/:id/sources/paddle/api-key', async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json({ product: studioProduct({ sources: [paddle] }) })
      }),
    )
    open(studioProduct({ sources: [] }))
    const user = userEvent.setup()
    await openSources()
    await user.click(screen.getByRole('button', { name: 'Connect Paddle' }))
    const input = screen.getByLabelText('Paddle API key')
    expect(input).toHaveAttribute('type', 'password')
    await user.type(input, '  pdl_live_apikey_secret ')
    await user.click(screen.getByRole('button', { name: 'Save key' }))
    await waitFor(() => expect(sent).toEqual({ apiKey: 'pdl_live_apikey_secret' }))
    const sources = screen.getByRole('region', { name: 'Connected sources' })
    expect(await within(sources).findByText(/Read-only API key · Last synced/)).toBeInTheDocument()
    expect(screen.queryByLabelText('Paddle API key')).not.toBeInTheDocument()
    expect(within(sources).queryByText(/pdl_live/)).not.toBeInTheDocument()
  })

  it('shows the provider error for a rejected key and keeps the form', async () => {
    server.use(
      http.post('*/api/v1/studio/products/:id/sources/lemon_squeezy/api-key', () =>
        HttpResponse.json({ error: { code: 'INVALID_API_KEY', message: 'Lemon Squeezy didn’t accept that key.' } }, { status: 400 }),
      ),
    )
    open(studioProduct({ sources: [] }))
    const user = userEvent.setup()
    await openSources()
    await user.click(screen.getByRole('button', { name: 'Connect Lemon Squeezy' }))
    await user.type(screen.getByLabelText('Lemon Squeezy API key'), 'nope')
    await user.click(screen.getByRole('button', { name: 'Save key' }))
    expect(await screen.findByText(/didn’t accept that key/)).toBeInTheDocument()
    expect(screen.getByLabelText('Lemon Squeezy API key')).toBeInTheDocument()
  })

  it('connects Dodo Payments with a pasted read-only key', async () => {
    let sent: unknown
    server.use(
      http.post('*/api/v1/studio/products/:id/sources/dodo_payments/api-key', async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json({ product: studioProduct({ sources: [{ ...paddle, kind: 'dodo_payments', externalRef: 'bus_123' }] }) })
      }),
    )
    open(studioProduct({ sources: [] }))
    const user = userEvent.setup()
    await openSources()
    await user.click(screen.getByRole('button', { name: 'Connect Dodo Payments' }))
    expect(screen.getByText(/Read access to Subscriptions, Payments, Refunds and Discounts only/)).toBeInTheDocument()
    const input = screen.getByLabelText('Dodo Payments API key')
    expect(input).toHaveAttribute('type', 'password')
    await user.type(input, 'dodo_live_secret')
    await user.click(screen.getByRole('button', { name: 'Save key' }))
    await waitFor(() => expect(sent).toEqual({ apiKey: 'dodo_live_secret' }))
    const sources = screen.getByRole('region', { name: 'Connected sources' })
    expect(await within(sources).findByText(/Read-only API key · Last synced/)).toBeInTheDocument()
    expect(screen.queryByLabelText('Dodo Payments API key')).not.toBeInTheDocument()
  })

  it('disconnects and offers to reconnect', async () => {
    let deleted = 0
    server.use(
      http.delete('*/api/v1/studio/products/:id/sources/paddle', () => {
        deleted++
        return HttpResponse.json({ product: studioProduct({ sources: [{ ...paddle, disconnectedAt: '2026-11-24T09:00:00Z' }] }) })
      }),
    )
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    open(studioProduct({ sources: [paddle] }))
    const sources = await openSources()
    const user = userEvent.setup()
    await user.click(within(sources).getByRole('button', { name: 'Disconnect' }))
    await waitFor(() => expect(deleted).toBe(1))
    expect(await within(sources).findByRole('button', { name: 'Reconnect Paddle' })).toBeInTheDocument()
  })
})
