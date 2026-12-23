import { screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { listingsEmptyKind } from './calls-to-action'
import { introParagraphs } from './category-intro'
import { emptyFilters } from './filters'

const noListings = http.get('*/api/v1/listings', () => HttpResponse.json({ listings: [], total: 0, limit: 24, offset: 0 }))

const settings = (waitlistMode: boolean) =>
  http.get('*/api/v1/settings', () =>
    HttpResponse.json({
      successFeeBps: 150, auctionDurationsDays: [7], loiThresholdCents: 5_000_000, loiThresholds: { USD: 5_000_000, EUR: 4_629_629, AUD: 7_638_888, CAD: 6_944_444, GBP: 0 }, earlyAccessHours: 48, freeSavedSearchLimit: 3,
      freeWatchlistLimit: 25, supportedCurrencies: ['USD'], fxRatesAsOf: '', waitlistMode, turnstileSiteKey: '', escrowFeePayer: 'buyer',
    }),
  )

describe('listingsEmptyKind', () => {
  it('tells an empty marketplace from a search that matched nothing', () => {
    expect(listingsEmptyKind(emptyFilters, 3)).toBe('results')
    expect(listingsEmptyKind(emptyFilters, 0)).toBe('no_supply')
    // The sort and the display currency aren't filters.
    expect(listingsEmptyKind({ ...emptyFilters, sort: 'price_asc', currency: 'EUR' }, 0)).toBe('no_supply')
    expect(listingsEmptyKind({ ...emptyFilters, q: 'crm' }, 0)).toBe('no_match')
    expect(listingsEmptyKind({ ...emptyFilters, categories: ['finance'] }, 0)).toBe('no_match')
  })
})

describe('empty marketplace', () => {
  it('shows buyer and seller next steps instead of "0 listings"', async () => {
    server.use(noListings)
    renderApp('/listings')
    const buyers = await screen.findByRole('group', { name: 'Hear about new listings first' })
    expect(within(buyers).getByRole('link', { name: 'Get the weekly digest' })).toHaveAttribute('href', '/newsletter?source=empty_marketplace')
    expect(within(buyers).getByRole('button', { name: 'Get listing alerts' })).toBeInTheDocument()
    const sellers = screen.getByRole('group', { name: 'Selling something you built?' })
    expect(within(sellers).getByRole('link', { name: 'Start a listing' })).toHaveAttribute('href', '/signup?next=/studio/listings/new')
    expect(within(sellers).getByRole('link', { name: 'Value your business' })).toHaveAttribute('href', '/valuation')
    expect(screen.queryByText('0 listings')).not.toBeInTheDocument()
    // No filters or sort over an empty grid.
    expect(screen.queryByRole('group', { name: 'Stage' })).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Sort by')).not.toBeInTheDocument()
  })

  it('sends a signed-in seller straight to the new-listing form', async () => {
    server.use(signedIn, noListings)
    renderApp('/listings')
    const sellers = await screen.findByRole('group', { name: 'Selling something you built?' })
    expect(await within(sellers).findByRole('link', { name: 'Start a listing' })).toHaveAttribute('href', '/studio/listings/new')
  })
})

describe('empty category page', () => {
  it('shows the intro paragraphs and alerts for that category', async () => {
    server.use(
      noListings,
      http.get('*/api/v1/categories/:category', () =>
        HttpResponse.json({ category: { category: 'finance', label: 'Finance', intro: 'First paragraph.\n\nSecond paragraph.', listings: 0 } }),
      ),
    )
    renderApp('/c/finance')
    expect(await screen.findByText('First paragraph.')).toBeInTheDocument()
    expect(screen.getByText('Second paragraph.')).toBeInTheDocument()
    const buyers = await screen.findByRole('heading', { name: 'Hear about new Finance listings first', level: 2 })
    expect(buyers).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Alert me about Finance' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Get the weekly digest' })).toHaveAttribute('href', '/newsletter?source=empty_category')
  })

  it('points buyers at the waitlist while waitlist mode is on', async () => {
    server.use(
      settings(true),
      noListings,
      http.get('*/api/v1/categories/:category', () =>
        HttpResponse.json({ category: { category: 'finance', label: 'Finance', intro: 'Intro.', listings: 0 } }),
      ),
    )
    renderApp('/c/finance')
    expect(await screen.findByRole('link', { name: 'Join the waitlist' })).toHaveAttribute('href', '/')
    expect(screen.queryByRole('link', { name: 'Get the weekly digest' })).not.toBeInTheDocument()
  })

  it('splits an intro on blank lines only', () => {
    expect(introParagraphs('One\nline wrapped.\n\n  Two  ')).toEqual(['One line wrapped.', 'Two'])
    expect(introParagraphs('')).toEqual([])
  })
})

describe('empty sold page', () => {
  it('replaces the empty table and list with one call to action', async () => {
    server.use(
      http.get('*/api/v1/sold', () => HttpResponse.json({ sales: [] })),
      http.get('*/api/v1/sold/aggregates', () => HttpResponse.json({ minSample: 5, categories: [] })),
      http.get('*/api/v1/sold/stories', () => HttpResponse.json({ stories: [] })),
    )
    renderApp('/sold')
    const panel = await screen.findByRole('group', { name: 'The first sales will appear here' })
    expect(within(panel).getByText(/once a category has 5 public sales/)).toBeInTheDocument()
    expect(within(panel).getByRole('link', { name: 'Value your business' })).toHaveAttribute('href', '/valuation')
    expect(within(panel).getByRole('link', { name: 'How to value a SaaS business' })).toHaveAttribute('href', '/guides/how-to-value-a-saas')
    expect(screen.queryByRole('heading', { name: 'Category medians' })).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Sales' })).not.toBeInTheDocument()
  })
})
