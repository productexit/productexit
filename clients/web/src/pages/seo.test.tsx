import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, useLocation } from 'react-router'
import { describe, expect, it } from 'vitest'
import { listingId, listingDetail } from '../test/mocks/fixtures'
import { testListings } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { App } from '../app'
import { AuthProvider } from '../features/auth/auth-provider'
import { renderApp } from '../test/render'
import { listingShortId } from '../features/listing/api'

function Probe() {
  const location = useLocation()
  return (
    <>
      <output data-testid="path">{location.pathname}</output>
      <output data-testid="search">{location.search}</output>
    </>
  )
}

describe('listing addresses', () => {
  it('reads the same short id from an id and a slug', () => {
    expect(listingShortId(listingId)).toBe('20000000')
    expect(listingShortId('shiplog-20000000')).toBe('20000000')
    expect(listingShortId('Shiplog-ABCDEF12')).toBe('abcdef12')
    expect(listingShortId('20000000')).toBe('20000000')
  })

  it('moves an old id address to the canonical slug address', async () => {
    const requested: string[] = []
    server.use(
      http.get('*/api/v1/listings/:id', ({ params }) => {
        requested.push(String(params.id))
        return HttpResponse.json({ listing: listingDetail() })
      }),
    )
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter initialEntries={[`/listings/${listingId}`]}>
          <AuthProvider>
            <App />
            <Probe />
          </AuthProvider>
        </MemoryRouter>
      </QueryClientProvider>,
    )
    expect(await screen.findByRole('heading', { name: 'ShipLog' })).toBeInTheDocument()
    await waitFor(() => expect(screen.getByTestId('path')).toHaveTextContent('/listings/shiplog-20000000'))
    // The page keeps its data across the move: no second fetch for the same listing.
    expect(requested).toEqual([listingId])
  })

  it('keeps a boost ad\'s tracking tags when it moves to the canonical address', async () => {
    const queries: string[] = []
    server.use(
      http.get('*/api/v1/listings/:id', ({ request }) => {
        queries.push(new URL(request.url).search)
        return HttpResponse.json({ listing: listingDetail() })
      }),
    )
    const tags = '?src=boost&utm_source=meta&utm_medium=paid_social&utm_campaign=boost-1234abcd'
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter initialEntries={[`/listings/old-name-20000000${tags}`]}>
          <AuthProvider>
            <App />
            <Probe />
          </AuthProvider>
        </MemoryRouter>
      </QueryClientProvider>,
    )
    expect(await screen.findByRole('heading', { name: 'ShipLog' })).toBeInTheDocument()
    await waitFor(() => expect(screen.getByTestId('path')).toHaveTextContent('/listings/shiplog-20000000'))
    expect(screen.getByTestId('search')).toHaveTextContent(tags)
    expect(queries).toHaveLength(1)
  })
})

describe('category landing page', () => {
  it('shows the editable intro and only that category', async () => {
    let query = ''
    server.use(
      http.get('*/api/v1/categories/:category', () =>
        HttpResponse.json({ category: { category: 'developer_tools', label: 'Developer tools', intro: 'Tools that developers pay for.', listings: 2 } }),
      ),
      http.get('*/api/v1/listings', ({ request }) => {
        query = new URL(request.url).search
        return HttpResponse.json({ listings: testListings.slice(0, 1), total: 1, limit: 24, offset: 0 })
      }),
    )
    renderApp('/c/developer_tools')
    expect(await screen.findByRole('heading', { name: 'Developer tools software and SaaS businesses for sale' })).toBeInTheDocument()
    expect(await screen.findByText('Tools that developers pay for.')).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'ShipLog' })).toHaveAttribute('href', '/listings/listing-20000000')
    expect(query).toContain('category=developer_tools')
  })

  it('treats an unknown category as not found', async () => {
    renderApp('/c/nonsense')
    expect(await screen.findByText(/isn't here|not found/i)).toBeInTheDocument()
  })
})
