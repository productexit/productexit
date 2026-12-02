import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { productId, studioProduct } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { VerifiedTrafficCard } from '../listing/traffic-card'

const domain = {
  kind: 'domain', externalRef: 'example.com', connectedAt: '2026-11-20T00:00:00Z', lastSyncedAt: '2026-11-20T00:00:00Z',
  syncStatus: 'idle', syncNote: '', disconnectedAt: null, promptDisconnect: false,
}
const plausible = { ...domain, kind: 'plausible', externalRef: 'app.example.com', lastSyncedAt: '2026-11-24T08:00:00Z' }

function open(product: Record<string, unknown>) {
  server.use(signedIn, http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product })))
  renderApp(`/studio/listings/${productId}`)
}

async function openSources() {
  await userEvent.click(await screen.findByRole('button', { name: 'Edit connected sources' }))
  return screen.getByRole('region', { name: 'Connected sources' })
}

afterEach(() => vi.restoreAllMocks())

describe('Plausible in Studio', () => {
  it('needs a verified domain first', async () => {
    open(studioProduct({ sources: [] }))
    const sources = await openSources()
    expect(within(sources).getByRole('button', { name: 'Connect Plausible' })).toBeDisabled()
    expect(within(sources).getByText(/Verify your domain first/)).toBeInTheDocument()
  })

  it('sends the key and site once and shows the connection', async () => {
    let sent: unknown
    server.use(
      http.post('*/api/v1/studio/products/:id/sources/plausible/api-key', async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json({ product: studioProduct({ sources: [plausible, domain] }) })
      }),
    )
    open(studioProduct({ sources: [domain] }))
    const user = userEvent.setup()
    const sources = await openSources()
    await user.click(within(sources).getByRole('button', { name: 'Connect Plausible' }))
    const site = screen.getByLabelText('Site domain in Plausible')
    expect(site).toHaveValue('example.com')
    await user.clear(site)
    await user.type(site, 'app.example.com')
    const key = screen.getByLabelText('Plausible Stats API key')
    expect(key).toHaveAttribute('type', 'password')
    await user.type(key, ' plausible-secret ')
    await user.click(screen.getByRole('button', { name: 'Save key' }))
    await waitFor(() => expect(sent).toEqual({ apiKey: 'plausible-secret', siteId: 'app.example.com' }))
    expect(await within(sources).findByText(/app\.example\.com · Last synced/)).toBeInTheDocument()
    expect(screen.queryByLabelText('Plausible Stats API key')).not.toBeInTheDocument()
  })

  it('disconnects', async () => {
    let deleted = 0
    server.use(
      http.delete('*/api/v1/studio/products/:id/sources/plausible', () => {
        deleted++
        return HttpResponse.json({ product: studioProduct({ sources: [{ ...plausible, disconnectedAt: '2026-11-24T09:00:00Z' }, domain] }) })
      }),
    )
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    open(studioProduct({ sources: [plausible, domain] }))
    const sources = await openSources()
    await userEvent.click(within(sources).getByRole('button', { name: 'Disconnect' }))
    await waitFor(() => expect(deleted).toBe(1))
    expect(await within(sources).findByRole('button', { name: 'Reconnect Plausible' })).toBeInTheDocument()
  })
})

describe('VerifiedTrafficCard', () => {
  const months = [
    { period: '2026-10-01T00:00:00Z', visitors: 1200, pageviews: 3400 },
    { period: '2026-11-01T00:00:00Z', visitors: 1500, pageviews: 4100 },
    { period: '2026-12-01T00:00:00Z', visitors: 90, pageviews: 200 },
  ]

  it('shows the last full month and the verified badge', () => {
    render(<VerifiedTrafficCard traffic={{ source: 'plausible', months, syncedAt: '2026-12-02T08:00:00Z', verifiedUntil: null }} />)
    expect(screen.getByText(/Verified by Plausible/)).toBeInTheDocument()
    expect(screen.getByText('Visitors, Nov 2026')).toBeInTheDocument()
    expect(screen.getByText('2,790')).toBeInTheDocument()
    expect(screen.getByText(/Dec 2026 \(so far\)/)).toBeInTheDocument()
  })

  it('says until when after a disconnect', () => {
    render(<VerifiedTrafficCard traffic={{ source: 'plausible', months: months.slice(0, 2), syncedAt: null, verifiedUntil: '2026-11-24T09:00:00Z' }} />)
    expect(screen.getByText(/Verified by Plausible until Nov 24, 2026/)).toBeInTheDocument()
    expect(screen.getByText('Visitors, Nov 2026')).toBeInTheDocument()
  })
})
