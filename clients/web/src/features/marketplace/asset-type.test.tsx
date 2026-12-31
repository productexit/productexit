import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { channelListing, listingChannel, listingDetail } from '../../test/mocks/fixtures'
import { settingsWith, testListings } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { defaultSearchName, fromSavedQuery, toSavedQuery } from '../watch/search-query'
import { readFilters, toApiQuery, writeFilters } from './filters'

const card = (overrides: Record<string, unknown>) =>
  server.use(http.get('*/api/v1/listings', () =>
    HttpResponse.json({ listings: [{ ...testListings[0], name: 'Card', ...overrides }], total: 1, limit: 24, offset: 0 })))
const article = async () => (await screen.findByRole('link', { name: 'Card' })).closest('article')!
const page = (listing: unknown) => {
  server.use(http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing })))
  renderApp('/listings/x-20000000')
}

describe('asset type filter', () => {
  it('round-trips through the URL, the API and saved searches', () => {
    const filters = readFilters(new URLSearchParams('type=mobile_app&type=bogus&type=company'))
    expect(filters.assetTypes).toEqual(['mobile_app', 'company'])
    expect(writeFilters(filters).getAll('type')).toEqual(['mobile_app', 'company'])
    expect(new URLSearchParams(toApiQuery(filters, 24)).getAll('assetType')).toEqual(['mobile_app', 'company'])
    expect(toSavedQuery(filters)).toEqual({ assetType: ['mobile_app', 'company'] })
    expect(fromSavedQuery(toSavedQuery(filters))).toEqual(filters)
    expect(defaultSearchName(filters)).toBe('Mobile app, Company')
  })

  it('filters from the sidebar, without channels while they are off', async () => {
    const seen: string[][] = []
    server.events.on('request:start', ({ request }) => {
      const url = new URL(request.url)
      if (url.pathname === '/api/v1/listings') seen.push(url.searchParams.getAll('assetType'))
    })
    renderApp('/listings')
    const user = userEvent.setup()
    const type = (await screen.findAllByRole('group', { name: 'Type' })).at(-1)!
    expect(within(type).queryByRole('checkbox', { name: 'YouTube channel' })).not.toBeInTheDocument()
    await user.click(within(type).getByRole('checkbox', { name: 'Mobile app' }))
    await waitFor(() => expect(seen.at(-1)).toEqual(['mobile_app']))
  })

  it('offers channels once they are on', async () => {
    server.use(settingsWith({ channelListingsEnabled: true }))
    renderApp('/listings')
    expect(await screen.findByRole('button', { name: 'YouTube channels' })).toBeInTheDocument()
  })
})

describe('billing model', () => {
  it('filters by free and one-time products', () => {
    const filters = readFilters(new URLSearchParams('billing=none&billing=one_time&billing=barter'))
    expect(filters.billingModels).toEqual(['none', 'one_time'])
    expect(new URLSearchParams(toApiQuery(filters, 24)).getAll('billingModel')).toEqual(['none', 'one_time'])
    expect(fromSavedQuery(toSavedQuery(filters))).toEqual(filters)
  })

  it.each([
    ['none', /Free, no billing · listed/],
    ['one_time', /One-time purchase · listed/],
    ['subscription', /Subscription billing · listed/],
  ])('says how a %s product charges on its page', async (billingModel, text) => {
    page(listingDetail(null, { billingModel }))
    expect(await screen.findByText(text)).toBeInTheDocument()
  })
})

describe('listing cards', () => {
  it('names the type unless it is a web app', async () => {
    card({ assetType: 'mobile_app' })
    renderApp('/listings')
    expect(within(await article()).getByText('Mobile app')).toBeInTheDocument()
  })

  it('leaves web apps unlabelled', async () => {
    card({})
    renderApp('/listings')
    expect(within(await article()).queryByText('Web app')).not.toBeInTheDocument()
  })

  it('shows a channel’s audience and revenue, never MRR', async () => {
    card({ assetType: 'social_channel', channel: listingChannel(), mrrCents: null })
    renderApp('/listings')
    const channel = within(await article())
    expect(channel.getByText('48,200')).toBeInTheDocument()
    expect(channel.getByText('310,000')).toBeInTheDocument()
    expect(channel.getByText('$1,420')).toBeInTheDocument()
    expect(channel.getByText('Revenue reviewed by staff Nov 2026')).toBeInTheDocument()
    expect(channel.queryByText(/MRR|verified/i)).not.toBeInTheDocument()
  })

  it('leaves out what a channel’s NDA hides', async () => {
    card({
      assetType: 'social_channel', mrrCents: null,
      channel: listingChannel({ subscribers: null, monthlyViews: null, monthlyRevenueCents: null, monthlyProfitCents: null, revenueReviewedAt: null }),
    })
    renderApp('/listings')
    const channel = within(await article())
    expect(channel.queryByText('Subscribers')).not.toBeInTheDocument()
    expect(channel.queryByText('Revenue/mo')).not.toBeInTheDocument()
    expect(channel.queryByText(/reviewed by staff/)).not.toBeInTheDocument()
  })
})

describe('listing page', () => {
  it('shows a channel’s facts in place of the SaaS sections', async () => {
    page(channelListing())
    expect(await screen.findByRole('heading', { level: 1, name: 'Quiet Money' })).toBeInTheDocument()
    expect(screen.getByText('YouTube channel')).toBeInTheDocument()
    const link = screen.getByRole('link', { name: 'youtube.com/@quietmoney' })
    expect(link).toHaveAttribute('href', 'https://www.youtube.com/@quietmoney')
    expect(link.getAttribute('rel')).toMatch(/noopener.*nofollow/)
    const facts = within(screen.getByRole('region', { name: 'The channel' }))
    expect(facts.getByText('Personal finance explainers')).toBeInTheDocument()
    expect(facts.getByText('In the YouTube Partner Program')).toBeInTheDocument()
    expect(facts.getByText('Voice-over is AI-generated. Music is licensed.')).toBeInTheDocument()
    expect(facts.getByText('Revenue reviewed by staff on Nov 12, 2026')).toBeInTheDocument()
    expect(facts.getByText(/isn’t a guarantee/)).toBeInTheDocument()
    expect(screen.getByText('≈ 2.0× annualized revenue')).toBeInTheDocument()
    const transfer = within(screen.getByRole('region', { name: 'How the transfer works' }))
    expect(transfer.getByText(/wait 7 days/)).toBeInTheDocument()
    expect(transfer.getByText(/AdSense account doesn’t transfer/)).toBeInTheDocument()
    expect(screen.queryByText(/MRR|recurring|billing ·|revenue verified/i)).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Tech & infrastructure' })).not.toBeInTheDocument()
  })

  it('leaves out what the NDA hides', async () => {
    page(channelListing({
      channelUrl: null, subscribers: null, monthlyViews: null, contentNotes: null, monthlyRevenueCents: null, monthlyProfitCents: null, revenueReviewedAt: null,
    }))
    const facts = within(await screen.findByRole('region', { name: 'The channel' }))
    expect(facts.queryByRole('link')).not.toBeInTheDocument()
    expect(facts.queryByText('Content notes')).not.toBeInTheDocument()
    expect(screen.queryByText('Subscribers')).not.toBeInTheDocument()
    expect(screen.queryByText(/annualized revenue|reviewed by staff/i)).not.toBeInTheDocument()
  })

  it('says a company is sold as shares only when that is the one way to buy it', async () => {
    page(listingDetail(null, { assetType: 'company', saleTypesAccepted: ['share'] }))
    expect(await screen.findByText('Sold as shares.')).toBeInTheDocument()
  })

  it('does not say so when an asset sale is possible too', async () => {
    page(listingDetail(null, { assetType: 'company', saleTypesAccepted: ['asset', 'share'] }))
    expect(await screen.findByText('Company')).toBeInTheDocument()
    expect(screen.queryByText('Sold as shares.')).not.toBeInTheDocument()
  })
})
