import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { beforeEach, describe, expect, it } from 'vitest'
import { signedIn, testListings } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { defaultSearchName, fromSavedQuery, toSavedQuery } from './search-query'
import { emptyFilters } from '../marketplace/filters'

const firstListingId = testListings[0]?.id ?? ''

beforeEach(() => sessionStorage.clear())

const search = (n: number, extra: Record<string, unknown> = {}) => ({
  id: `c0000000-0000-4000-8000-00000000000${n}`, name: `Search ${n}`, query: { category: ['finance'], maxPriceCents: 5_000_000 },
  alertFrequency: 'daily', lastAlertedAt: null, createdAt: '2026-11-20T00:00:00Z', paused: false, ...extra,
})

describe('search queries', () => {
  it('round-trips marketplace filters and names them', () => {
    const filters = { ...emptyFilters, categories: ['finance' as const], minPrice: 10_000, maxPrice: 50_000, revenueVerified: true }
    const query = toSavedQuery(filters)
    expect(query).toEqual({ category: ['finance'], minPriceCents: 1_000_000, maxPriceCents: 5_000_000, revenueVerified: true })
    expect(fromSavedQuery(query)).toEqual(filters)
    expect(defaultSearchName(filters)).toBe('Finance · $10k–$50k · Verified revenue')
    expect(defaultSearchName(emptyFilters)).toBe('All listings')
  })
})

describe('watchlist', () => {
  it('watches and unwatches from a card', async () => {
    const calls: string[] = []
    let watched = false
    server.use(
      signedIn,
      http.get('*/api/v1/me/watchlist', () => HttpResponse.json({ listings: watched ? [testListings[0]] : [] })),
      http.put('*/api/v1/listings/:id/watch', () => {
        calls.push('PUT')
        watched = true
        return new HttpResponse(null, { status: 204 })
      }),
      http.delete('*/api/v1/listings/:id/watch', () => {
        calls.push('DELETE')
        watched = false
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Watch ShipLog' }))
    await waitFor(() => expect(calls).toEqual(['PUT']))
    const stop = await screen.findByRole('button', { name: 'Stop watching ShipLog' })
    expect(stop).toHaveAttribute('aria-pressed', 'true')
    await user.click(stop)
    await waitFor(() => expect(calls).toEqual(['PUT', 'DELETE']))
  })

  it('sends a signed-out visitor to sign in and watches the listing afterwards', async () => {
    const calls: string[] = []
    renderApp('/')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Watch ShipLog' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    expect(sessionStorage.getItem('productexit.pendingWatch')).toBe(firstListingId)
    // Signed in again: the pending heart is applied once.
    server.use(
      signedIn,
      http.put('*/api/v1/listings/:id/watch', ({ params }) => {
        calls.push(String(params.id))
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/')
    await waitFor(() => expect(calls).toEqual([firstListingId]))
    expect(sessionStorage.getItem('productexit.pendingWatch')).toBeNull()
  })

  it('lists watched listings and greys out ones that are gone', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/me/watchlist', () =>
        HttpResponse.json({ listings: [{ ...testListings[0], status: 'published' }, { ...testListings[1], status: 'sold' }] }),
      ),
    )
    renderApp('/watchlist')
    expect(await screen.findByRole('heading', { name: 'Watchlist' })).toBeInTheDocument()
    const sold = (await screen.findByText('Sold')).closest('li')
    expect(sold).toHaveClass('opacity-60')
  })
})

describe('saved searches', () => {
  it('saves the current filters with a name and alert frequency', async () => {
    let body: unknown
    server.use(
      signedIn,
      http.post('*/api/v1/me/saved-searches', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json({ search: search(1) }, { status: 201 })
      }),
    )
    renderApp('/listings?category=finance&max=50000')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Save search' }))
    const dialog = await screen.findByRole('dialog', { name: 'Save this search' })
    expect(within(dialog).getByLabelText('Name')).toHaveValue('Finance · under $50k')
    await user.selectOptions(within(dialog).getByLabelText('Email me'), 'instant')
    await user.click(within(dialog).getByRole('button', { name: 'Save search' }))
    await waitFor(() =>
      expect(body).toEqual({ name: 'Finance · under $50k', query: { category: ['finance'], maxPriceCents: 5_000_000, currency: 'USD' }, alertFrequency: 'instant' }),
    )
    expect(await screen.findByRole('status')).toHaveTextContent('Saved')
  })

  it('renames, re-times, opens and deletes', async () => {
    const calls: unknown[] = []
    let rows = [search(1), search(2)]
    server.use(
      signedIn,
      http.get('*/api/v1/me/saved-searches', () => HttpResponse.json({ searches: rows })),
      http.patch('*/api/v1/me/saved-searches/:id', async ({ request, params }) => {
        calls.push([params.id, await request.json()])
        return HttpResponse.json({ search: search(1) })
      }),
      http.delete('*/api/v1/me/saved-searches/:id', ({ params }) => {
        calls.push(['delete', params.id])
        rows = rows.filter((r) => r.id !== params.id)
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/account/saved-searches')
    const user = userEvent.setup()
    const [first] = await within(await screen.findByRole('main')).findAllByRole('listitem')
    if (!first) throw new Error('no saved searches rendered')
    expect(within(first).getByRole('link', { name: 'Open search' })).toHaveAttribute('href', '/listings?category=finance&max=50000')
    await user.selectOptions(within(first).getByLabelText('Alerts'), 'weekly')
    await waitFor(() => expect(calls[0]).toEqual([search(1).id, { alertFrequency: 'weekly' }]))
    const name = within(first).getByLabelText('Name')
    await user.clear(name)
    await user.type(name, 'Cheap finance')
    await user.tab()
    await waitFor(() => expect(calls[1]).toEqual([search(1).id, { name: 'Cheap finance' }]))
    await user.click(within(first).getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(calls[2]).toEqual(['delete', search(1).id]))
  })
})
