import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { readFilters, toApiQuery, writeFilters } from './filters'

/** Record the query string of every listings request. */
function captureListingRequests() {
  const seen: URLSearchParams[] = []
  server.events.on('request:start', ({ request }) => {
    const url = new URL(request.url)
    if (url.pathname === '/api/v1/listings') seen.push(url.searchParams)
  })
  return seen
}

describe('marketplace', () => {
  it('shows listings to anonymous visitors', async () => {
    renderApp('/listings')
    const shipLog = (await screen.findByRole('link', { name: 'ShipLog' })).closest('article')!
    expect(screen.getByText('2 listings')).toBeInTheDocument()

    // Post-revenue card: revenue metrics and a whole-dollar price.
    expect(within(shipLog).getByText('$2,140')).toBeInTheDocument()
    expect(within(shipLog).getByText('186')).toBeInTheDocument()
    expect(within(shipLog).getByText('14 mo')).toBeInTheDocument()
    expect(within(shipLog).getByText('$64,000')).toBeInTheDocument()
    expect(within(shipLog).getByText('Post-revenue')).toBeInTheDocument()

    // Pre-revenue card: traction signals instead of MRR.
    const queuebird = screen.getByRole('link', { name: 'Queuebird' }).closest('article')!
    expect(within(queuebird).getByText('Waitlist')).toBeInTheDocument()
    expect(within(queuebird).getByText('1,200')).toBeInTheDocument()
    expect(within(queuebird).queryByText('MRR')).not.toBeInTheDocument()

    expect(screen.getByRole('link', { name: 'ShipLog' })).toHaveAttribute(
      'href',
      '/listings/listing-20000000',
    )
  })

  it('shows auctions with their current bid and filters by format', async () => {
    const requests = captureListingRequests()
    renderApp('/listings')
    const user = userEvent.setup()
    const queuebird = (await screen.findByRole('link', { name: 'Queuebird' })).closest('article')!
    expect(within(queuebird).getByText('Auction')).toBeInTheDocument()
    expect(within(queuebird).getByText('Current bid')).toBeInTheDocument()
    expect(within(queuebird).getByText('$12,500')).toBeInTheDocument()
    expect(within(queuebird).getByText(/3 bids/)).toBeInTheDocument()

    await user.click(screen.getAllByRole('checkbox', { name: 'Auction' }).at(-1)!)
    await waitFor(() => expect(requests.at(-1)!.get('listingType')).toBe('auction'))
  })

  it('shows the success fee from platform settings', async () => {
    renderApp('/')
    expect(await screen.findByText(/5% of the final sale price/)).toBeInTheDocument()
  })

  it('sends filters to the API and keeps them in the URL', async () => {
    const requests = captureListingRequests()
    renderApp('/listings')
    const user = userEvent.setup()
    await screen.findByRole('link', { name: 'ShipLog' })

    // Filters render twice (mobile <details> + desktop); use the desktop copy.
    const finance = screen.getAllByRole('checkbox', { name: 'Finance' }).at(-1)!
    await user.click(finance)
    await user.click(screen.getAllByRole('checkbox', { name: 'Verified revenue only' }).at(-1)!)
    await user.click(screen.getAllByRole('checkbox', { name: 'Pre-revenue' }).at(-1)!)
    await user.selectOptions(screen.getByLabelText('Sort by'), 'price_desc')

    await waitFor(() => {
      const last = requests.at(-1)!
      expect(last.getAll('category')).toEqual(['finance'])
      expect(last.get('revenueVerified')).toBe('true')
      expect(last.get('stage')).toBe('pre_revenue')
      expect(last.get('sort')).toBe('price_desc')
    })
    expect(await screen.findByText('1 listing')).toBeInTheDocument()
    expect(screen.getAllByRole('checkbox', { name: 'Pre-revenue' }).at(-1)).toBeChecked()
  })

  it('converts the price range to cents', async () => {
    const requests = captureListingRequests()
    renderApp('/listings')
    const user = userEvent.setup()
    await screen.findByRole('link', { name: 'ShipLog' })

    const min = screen.getAllByLabelText('Min').at(-1)!
    await user.type(min, '10,000{Enter}')
    await waitFor(() => expect(requests.at(-1)!.get('minPriceCents')).toBe('1000000'))
  })

  it('searches from the hero', async () => {
    const requests = captureListingRequests()
    renderApp('/listings')
    const user = userEvent.setup()
    const search = await screen.findByRole('combobox', { name: 'Search listings' })
    await user.type(search, 'changelog{Enter}')
    await waitFor(() => expect(requests.at(-1)!.get('q')).toBe('changelog'))
    expect(screen.getByRole('combobox', { name: 'Search listings' })).toHaveValue('changelog')
  })

  it('autocompletes a matching site and opens it', async () => {
    renderApp('/listings')
    const user = userEvent.setup()
    const search = await screen.findByRole('combobox', { name: 'Search listings' })
    await user.type(search, 'next')

    const list = await screen.findByRole('listbox', { name: 'Search suggestions' })
    const shipLog = await within(list).findByRole('option', { name: /ShipLog/ })
    expect(within(list).queryByRole('option', { name: /Queuebird/ })).not.toBeInTheDocument()
    expect(within(list).getByRole('option', { name: /Next\.js/ })).toBeInTheDocument()

    await user.click(shipLog)
    expect(await screen.findByRole('heading', { level: 1, name: 'ShipLog' })).toBeInTheDocument()
  })

  it('applies a niche from autocomplete', async () => {
    const requests = captureListingRequests()
    renderApp('/listings')
    const user = userEvent.setup()
    const search = await screen.findByRole('combobox', { name: 'Search listings' })
    await user.type(search, 'fin')
    const list = await screen.findByRole('listbox', { name: 'Search suggestions' })
    await user.click(await within(list).findByRole('option', { name: /Finance/ }))
    await waitFor(() => expect(requests.at(-1)!.get('category')).toBe('finance'))
    expect(screen.getAllByRole('checkbox', { name: 'Finance' }).at(-1)).toBeChecked()
  })

  it('filters the category list while browsing', async () => {
    renderApp('/listings')
    const user = userEvent.setup()
    await screen.findByRole('link', { name: 'ShipLog' })
    const find = screen.getAllByRole('searchbox', { name: 'Find a category' }).at(-1)!
    const group = find.closest('fieldset')!
    await user.type(find, 'gov')
    expect(within(group).getByRole('checkbox', { name: 'Government' })).toBeInTheDocument()
    expect(within(group).queryByRole('checkbox', { name: 'Education' })).not.toBeInTheDocument()
    expect(within(group).queryByRole('checkbox', { name: 'Finance' })).not.toBeInTheDocument()
  })

  it('shows an empty state when filters match nothing', async () => {
    server.use(http.get('*/api/v1/listings', () => HttpResponse.json({ listings: [], total: 0, limit: 24, offset: 0 })))
    renderApp('/listings?stage=pre_revenue')
    const empty = await screen.findByRole('group', { name: 'No listings match these filters.' })
    expect(within(empty).getByRole('button', { name: 'Save this search' })).toBeInTheDocument()
    expect(within(empty).getByRole('button', { name: 'Clear all filters' })).toBeInTheDocument()
  })

  it('shows an error with retry', async () => {
    server.use(
      http.get('*/api/v1/listings', () =>
        HttpResponse.json({ error: { code: 'VALIDATION_FAILED', message: 'Bad filter.' } }, { status: 400 }),
      ),
    )
    renderApp('/listings')
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Bad filter.')
    expect(within(alert).getByRole('button', { name: 'Try again' })).toBeInTheDocument()
  })
})

describe('marketplace filters', () => {
  it('round-trips through the URL and drops invalid values', () => {
    const f = readFilters(
      new URLSearchParams('q=ship&category=finance&category=bogus&billing=seat_based&stage=nope&min=500&max=abc&stack=Go&sort=price_asc'),
    )
    expect(f).toMatchObject({
      q: 'ship',
      categories: ['finance'],
      billingModels: ['seat_based'],
      stage: null,
      minPrice: 500,
      maxPrice: null,
      techStack: ['Go'],
      sort: 'price_asc',
    })
    expect(readFilters(writeFilters(f))).toEqual(f)
  })

  it('builds the API query in cents', () => {
    const q = new URLSearchParams(toApiQuery(readFilters(new URLSearchParams('min=12500&billing=usage_based')), 24))
    expect(q.get('minPriceCents')).toBe('1250000')
    expect(q.get('billingModel')).toBe('usage_based')
    expect(q.get('limit')).toBe('24')
  })
})

describe('SaaS metric filters', () => {
  it('reads and writes percentages and sends them to the API', () => {
    const filters = readFilters(new URLSearchParams('maxChurn=2.5&minNrr=105&minGrowth=-5&minMargin=20&sort=profit_desc'))
    expect(filters).toMatchObject({ maxChurn: 2.5, minNrr: 105, minGrowth: -5, minMargin: 20, sort: 'profit_desc' })
    expect(writeFilters(filters).toString()).toContain('maxChurn=2.5')
    const query = new URLSearchParams(toApiQuery(filters, 24))
    expect(query.get('maxChurn')).toBe('2.5')
    expect(query.get('minGrowth')).toBe('-5')
    expect(query.get('sort')).toBe('profit_desc')
  })

  it('drops values that are not numbers', () => {
    const filters = readFilters(new URLSearchParams('maxChurn=abc&minNrr='))
    expect(filters.maxChurn).toBeNull()
    expect(filters.minNrr).toBeNull()
  })

  it('filters from the sidebar', async () => {
    const requests = captureListingRequests()
    renderApp('/listings')
    const user = userEvent.setup()
    const input = (await screen.findAllByLabelText('Churn at most (monthly)')).at(-1)!
    await user.type(input, '3{Enter}')
    await waitFor(() => expect(requests.at(-1)!.get('maxChurn')).toBe('3'))
  })
})
