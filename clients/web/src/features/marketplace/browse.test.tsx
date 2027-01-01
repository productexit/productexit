import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { settingsWith, testListings } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { browseUrl, pageNumbers, readPage } from './browse-url'
import { clearFilters, filterChips } from './filter-chips'
import { emptyFilters } from './filters'
import { isAllSoftware, kindOf, softwareTypes, withKind } from './kind'

const channelsOn = () => server.use(settingsWith({ channelListingsEnabled: true }))

/** `total` listings, answered a page at a time as the API does. */
function manyListings(total: number) {
  const seen: URLSearchParams[] = []
  server.use(
    http.get('*/api/v1/listings', ({ request }) => {
      const q = new URL(request.url).searchParams
      seen.push(q)
      const offset = Number(q.get('offset') ?? 0)
      const limit = Number(q.get('limit') ?? 24)
      const listings = Array.from({ length: Math.max(0, Math.min(limit, total - offset)) }, (_, i) => ({
        ...testListings[0], id: `20000000-0000-4000-8000-${String(offset + i).padStart(12, '0')}`, name: `Listing ${offset + i + 1}`,
      }))
      return HttpResponse.json({ listings, total, limit, offset })
    }),
  )
  return seen
}

describe('kinds', () => {
  it('sorts asset types into tabs', () => {
    expect(kindOf([])).toBe('all')
    expect(kindOf(['api'])).toBe('software')
    expect(kindOf(['social_channel'])).toBe('channel')
    expect(kindOf(['api', 'social_channel'])).toBe('all')
    expect(isAllSoftware(softwareTypes)).toBe(true)
    expect(isAllSoftware(['api'])).toBe(false)
  })

  it('drops what a channel can never match, and keeps the rest', () => {
    const next = withKind({ ...emptyFilters, maxPrice: 500, techStack: ['Go'], maxChurn: 3, revenueVerified: true, sort: 'mrr_desc' }, 'channel')
    expect(next).toEqual({ ...emptyFilters, assetTypes: ['social_channel'], maxPrice: 500 })
  })
})

describe('browse addresses', () => {
  it('has no trailing slash, which the iPhone app would open as a listing', () => {
    expect(browseUrl()).toBe('/listings')
    expect(browseUrl({ ...emptyFilters, stage: 'pre_revenue' }, 3)).toBe('/listings?stage=pre_revenue&page=3')
  })

  it('reads only real page numbers', () => {
    const page = (value: string) => readPage(new URLSearchParams({ page: value }))
    expect([page('3'), page('0'), page('-1'), page('2.5'), page('x'), page('9999')]).toEqual([3, 1, 1, 1, 1, 400])
  })

  it('links the ends and the neighbours', () => {
    expect(pageNumbers(1, 1)).toEqual([1])
    expect(pageNumbers(1, 9)).toEqual([1, 2, null, 9])
    expect(pageNumbers(4, 9)).toEqual([1, 2, 3, 4, 5, null, 9])
    expect(pageNumbers(5, 9)).toEqual([1, null, 4, 5, 6, null, 9])
    expect(pageNumbers(9, 9)).toEqual([1, null, 8, 9])
  })
})

describe('filter chips', () => {
  it('has one for each filter, but none for a whole tab', () => {
    const chips = filterChips({ ...emptyFilters, assetTypes: ['api'], categories: ['finance'], maxPrice: 10_000 }, 'USD')
    expect(chips.map((c) => c.label)).toEqual(['API', 'Finance', 'Up to $10,000'])
    expect(chips[0]!.without.assetTypes).toEqual(softwareTypes)
    expect(filterChips(withKind(emptyFilters, 'software'), 'USD')).toEqual([])
    expect(filterChips(withKind(emptyFilters, 'channel'), 'USD')).toEqual([])
  })

  it('keeps the tab and the order when everything is cleared', () => {
    expect(clearFilters({ ...emptyFilters, assetTypes: ['social_channel'], q: 'x', sort: 'price_asc' }))
      .toEqual({ ...emptyFilters, assetTypes: ['social_channel'], sort: 'price_asc' })
  })
})

describe('browse page', () => {
  it('pages through 200 listings and starts again when a filter changes', async () => {
    const seen = manyListings(200)
    renderApp('/listings')
    const user = userEvent.setup()
    expect(await screen.findByText('1–24 of 200 listings')).toBeInTheDocument()
    const nav = screen.getByRole('navigation', { name: 'Pages' })
    expect(within(nav).getByRole('link', { name: 'Page 9' })).toHaveAttribute('href', '/listings?page=9')
    await user.click(within(nav).getByRole('link', { name: 'Page 9' }))
    const status = await screen.findByText('193–200 of 200 listings')
    expect(status).toHaveFocus()
    expect(seen.at(-1)!.get('offset')).toBe('192')
    expect(screen.getAllByRole('article')).toHaveLength(8)
    expect(screen.queryByRole('link', { name: 'Next page' })).not.toBeInTheDocument()

    await user.selectOptions(screen.getByLabelText('Sort by'), 'price_asc')
    expect(await screen.findByText('1–24 of 200 listings')).toBeInTheDocument()
    expect(seen.at(-1)!.get('offset')).toBe('0')
  })

  it('goes to the last page when a link is past the end', async () => {
    manyListings(30)
    renderApp('/listings?page=7')
    expect(await screen.findByText('25–30 of 30 listings')).toBeInTheDocument()
  })

  it('switches to channels, with only the filters that suit them', async () => {
    channelsOn()
    const seen = manyListings(3)
    renderApp('/listings?stack=Go&max=5000')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'YouTube channels' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'YouTube channels for sale' })).toBeInTheDocument()
    await waitFor(() => expect(seen.at(-1)!.getAll('assetType')).toEqual(['social_channel']))
    expect(seen.at(-1)!.has('techStack')).toBe(false)
    expect(seen.at(-1)!.get('maxPriceCents')).toBe('500000')
    expect(screen.queryByRole('group', { name: 'SaaS metrics' })).not.toBeInTheDocument()
    expect(screen.queryByRole('option', { name: 'Highest MRR' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Software' }))
    await waitFor(() => expect(seen.at(-1)!.getAll('assetType')).toEqual([...softwareTypes]))
    // Every type is on, so none shows as picked, and picking one narrows to it.
    const api = screen.getAllByRole('checkbox', { name: 'API' }).at(-1)!
    expect(api).not.toBeChecked()
    await user.click(api)
    await waitFor(() => expect(seen.at(-1)!.getAll('assetType')).toEqual(['api']))
  })

  it('removes a filter from its chip and keeps the focus in the row', async () => {
    const seen = manyListings(3)
    renderApp('/listings?category=finance&stage=pre_revenue')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Remove filter: Finance' }))
    await waitFor(() => expect(seen.at(-1)!.has('category')).toBe(false))
    const left = screen.getByRole('button', { name: 'Remove filter: Pre-revenue' })
    expect(left).toHaveFocus()
    await user.click(left)
    await waitFor(() => expect(seen.at(-1)!.has('stage')).toBe(false))
    expect(await screen.findByText('3 listings')).toHaveFocus()
  })

  it('keeps an empty filtered view out of search, and only that', async () => {
    const robots = () => document.head.querySelector('meta[name="robots"]')
    manyListings(0)
    const empty = renderApp('/listings?type=api')
    await screen.findByText('No listings match these filters.')
    expect(robots()).toHaveAttribute('content', 'noindex')
    empty.unmount()
    expect(robots()).toBeNull()

    manyListings(3)
    renderApp('/listings?type=api')
    await screen.findByText('3 listings')
    expect(robots()).toBeNull()
  })

  it('invites the first channel seller when none are listed', async () => {
    channelsOn()
    manyListings(0)
    renderApp('/listings?type=social_channel')
    const empty = await screen.findByRole('group', { name: 'No YouTube channels are listed right now.' })
    expect(within(empty).getByRole('link', { name: 'List your channel' })).toHaveAttribute('href', '/signup?next=/studio/listings/new')
  })
})

describe('homepage', () => {
  it('forwards old filtered links to the browse page', async () => {
    const seen = manyListings(3)
    renderApp('/?category=finance&max=5000')
    expect(await screen.findByRole('button', { name: 'Remove filter: Finance' })).toBeInTheDocument()
    expect(seen.at(-1)!.get('maxPriceCents')).toBe('500000')
  })

  it('stays put for links that only say where they came from', async () => {
    renderApp('/?src=email')
    expect(await screen.findByRole('heading', { name: 'For sale now' })).toBeInTheDocument()
  })

  it('shows a sample and links to the rest', async () => {
    channelsOn()
    manyListings(200)
    renderApp('/')
    expect(await screen.findByRole('link', { name: 'See all 200 listings' })).toHaveAttribute('href', '/listings')
    // Five listings and the invitation to list a channel.
    expect(await screen.findByRole('heading', { name: 'Run a YouTube channel?' })).toBeInTheDocument()
    expect(screen.getAllByRole('article')).toHaveLength(5)
  })

  it('searches one kind from the hero', async () => {
    channelsOn()
    const seen = manyListings(3)
    renderApp('/')
    const user = userEvent.setup()
    await user.selectOptions(await screen.findByLabelText('What to search'), 'channel')
    await user.type(screen.getByRole('combobox', { name: 'Search listings' }), 'finance{Enter}')
    expect(await screen.findByRole('heading', { level: 1, name: 'YouTube channels for sale' })).toBeInTheDocument()
    await waitFor(() => expect([seen.at(-1)!.get('q'), seen.at(-1)!.get('assetType')]).toEqual(['finance', 'social_channel']))
  })

  it('switches what changes hands', async () => {
    channelsOn()
    renderApp('/')
    await userEvent.setup().click(await screen.findByRole('button', { name: 'YouTube channel' }))
    expect(screen.getByText('Channel on a Brand Account')).toBeInTheDocument()
    expect(screen.queryByText('Code repository')).not.toBeInTheDocument()
  })

  it('offers no channels while they are off', async () => {
    renderApp('/')
    expect(await screen.findByRole('link', { name: /Web apps/ })).toHaveAttribute('href', '/listings?type=web_app')
    await screen.findByText(/5% of the final sale price/)
    expect(screen.queryByRole('link', { name: /YouTube channel|List your channel/ })).not.toBeInTheDocument()
    expect(screen.queryByLabelText('What to search')).not.toBeInTheDocument()
  })
})
