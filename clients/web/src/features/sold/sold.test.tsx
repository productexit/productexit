import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { beforeEach, describe, expect, it } from 'vitest'
import { deal, dealId } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { saleTitle } from './format'
import { soldSaleSchema } from './schemas'

const sale = (overrides: Record<string, unknown> = {}) => ({
  id: '50000000-0000-4000-8000-000000000001', visibility: 'full', name: 'LedgerLoop', priceCents: 4_000_000, currency: 'USD', assetType: 'web_app',
  category: 'fintech', categoryLabel: 'Fintech', businessModel: 'subscription', mrrBand: '$1k–$5k/month', priceBand: '$25k–$50k',
  multipleX100: 333, daysToSell: 41, completedOn: '2026-11-01T10:00:00Z', badges: ['revenue'], ...overrides,
})

const aggregates = {
  minSample: 5,
  categories: [
    { category: 'fintech', label: 'Fintech', sampleSize: 2, medianMultipleX100: null, medianDaysToSell: null },
    { category: 'marketing_sales', label: 'Marketing & sales', sampleSize: 0, medianMultipleX100: null, medianDaysToSell: null },
  ],
}

beforeEach(() => localStorage.clear())

it('names an anonymous channel sale as a channel', () => {
  const channel = soldSaleSchema.parse(sale({ visibility: 'anonymous', name: null, priceCents: null, assetType: 'social_channel', categoryLabel: 'Media' }))
  expect(saleTitle(channel)).toBe('Media YouTube channel')
})

describe('recently sold', () => {
  it('shows the name and price of a full sale, the band of an anonymous one, and withholds medians under five sales', async () => {
    server.use(
      http.get('*/api/v1/sold', () =>
        HttpResponse.json({
          sales: [
            sale(),
            sale({ id: '50000000-0000-4000-8000-000000000002', visibility: 'anonymous', name: null, priceCents: null,
              category: 'marketing_sales', categoryLabel: 'Marketing & sales', multipleX100: null, daysToSell: null, badges: [] }),
          ],
        })),
      http.get('*/api/v1/sold/aggregates', () => HttpResponse.json(aggregates)),
      http.get('*/api/v1/sold/stories', () => HttpResponse.json({ stories: [] })),
    )
    renderApp('/sold')

    expect(await screen.findByRole('heading', { name: 'LedgerLoop' })).toBeInTheDocument()
    expect(screen.getByText(/\$40,000/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Marketing & sales software business' })).toBeInTheDocument()
    expect(screen.getByText('$25k–$50k')).toBeInTheDocument()
    expect(screen.getByText('3.33x annual revenue')).toBeInTheDocument()
    expect(screen.getByText('Revenue verified')).toBeInTheDocument()
    // Fintech has two sales, so its medians are withheld. Categories with no sales aren't listed.
    expect(screen.getAllByText('Needs 5 sales')).toHaveLength(1)
    expect(screen.queryByRole('row', { name: /Marketing/ })).not.toBeInTheDocument()
  })
})

describe('guides', () => {
  it('keeps links to this site inside the app and opens outside links in a new tab', async () => {
    server.use(
      http.get('*/api/v1/guides/:slug', () =>
        HttpResponse.json({
          guide: {
            slug: 'how-to-value-a-saas', title: 'How to value a SaaS business', description: 'Multiples.', date: '2026-04-01',
            author: 'Product Exit', tags: ['valuation'],
            body: '## Start here\n\nSee the [valuation tool](/valuation) and [an outside source](https://example.com).',
          },
        })),
    )
    renderApp('/guides/how-to-value-a-saas')

    expect(await screen.findByRole('heading', { name: 'Start here' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'valuation tool' })).toHaveAttribute('href', '/valuation')
    expect(screen.getByRole('link', { name: 'valuation tool' })).not.toHaveAttribute('target')
    expect(screen.getByRole('link', { name: 'an outside source' })).toHaveAttribute('target', '_blank')
  })
})

describe('the seller chooses how a completed sale shows', () => {
  it('asks once, then saves the choice', async () => {
    let body: unknown = null
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () =>
        HttpResponse.json({ deal: deal({ viewerRole: 'seller', status: 'completed', completedAt: '2026-11-20T10:00:00Z' }) })),
      http.put('*/api/v1/deals/:id/sale-visibility', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json({ deal: deal({ viewerRole: 'seller', status: 'completed', saleVisibility: 'full', saleVisibilityAnswered: true }) })
      }),
    )
    renderApp(`/deals/${dealId}`)

    expect(await screen.findByRole('group', { name: 'Show this sale publicly?' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('radio', { name: /Full/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Save choice' }))
    await waitFor(() => expect(body).toEqual({ visibility: 'full' }))
  })
})
