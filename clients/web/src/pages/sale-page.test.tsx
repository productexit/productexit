import { screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { softwareTypes } from '../features/marketplace/kind'
import { testListings } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

/** Answers every search with these listings and records what was asked. */
function answer(listings: typeof testListings) {
  const asked: URLSearchParams[] = []
  server.use(
    http.get('*/api/v1/listings', ({ request }) => {
      asked.push(new URL(request.url).searchParams)
      return HttpResponse.json({ listings, total: listings.length, limit: 24, offset: 0 })
    }),
  )
  return asked
}

describe('"for sale" pages', () => {
  it('lists software with a count, the answers and the narrower pages', async () => {
    const asked = answer(testListings)
    renderApp('/software-businesses-for-sale')
    expect(await screen.findByRole('link', { name: 'ShipLog' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 1, name: 'Software businesses for sale' })).toBeInTheDocument()
    expect(screen.getByText(`${testListings.length} listings for sale now`)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'How is my payment protected?' })).toBeInTheDocument()
    const more = within(screen.getByRole('navigation', { name: 'More for sale' }))
    expect(more.getByRole('link', { name: 'Mobile apps for sale' })).toHaveAttribute('href', '/software-businesses-for-sale/mobile-apps')
    expect(asked[0]!.getAll('assetType')).toEqual([...softwareTypes])
  })

  it('asks for prices below $5,000, in dollars', async () => {
    const asked = answer(testListings)
    renderApp('/software-businesses-for-sale/under-5000')
    expect(await screen.findByRole('link', { name: 'ShipLog' })).toBeInTheDocument()
    expect(asked[0]!.get('maxPriceCents')).toBe('499900')
    expect(asked[0]!.get('currency')).toBe('USD')
  })

  it('offers an alert when nothing is for sale', async () => {
    const asked = answer([])
    renderApp('/software-businesses-for-sale/mobile-apps')
    expect(await screen.findByRole('heading', { name: 'Nothing here is for sale right now.' })).toBeInTheDocument()
    expect(screen.queryByText(/for sale now/)).not.toBeInTheDocument()
    expect(asked[0]!.getAll('assetType')).toEqual(['mobile_app'])
  })

  it('has no page for a list that does not exist', async () => {
    renderApp('/software-businesses-for-sale/nope')
    expect(await screen.findByRole('heading', { name: /not found/i })).toBeInTheDocument()
  })
})
