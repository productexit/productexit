import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { server } from '../../test/mocks/server'
import { studioProduct, productId } from '../../test/mocks/fixtures'
import { LowerPriceCard } from './lower-price'
import { validateLowerPrice } from './lower-price-rules'

describe('validateLowerPrice', () => {
  it('accepts a lower price', () => {
    expect(validateLowerPrice('9,500', 1_000_000, 'USD')).toEqual({ cents: 950_000 })
    expect(validateLowerPrice('9999.99', 1_000_000, 'USD')).toEqual({ cents: 999_999 })
  })
  it('rejects equal, higher and invalid prices', () => {
    expect(validateLowerPrice('10,000', 1_000_000, 'USD').error).toMatch(/lower than the current \$10,000\.00/)
    expect(validateLowerPrice('12000', 1_000_000, 'USD').error).toMatch(/lower than/)
    expect(validateLowerPrice('', 1_000_000, 'USD').error).toMatch(/Enter a price/)
    expect(validateLowerPrice('0', 1_000_000, 'USD').error).toMatch(/Enter a price/)
    expect(validateLowerPrice('abc', 1_000_000, 'USD').error).toMatch(/Enter a price/)
  })
})

function setup() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  render(
    <QueryClientProvider client={qc}>
      <LowerPriceCard productId={productId} askingPriceCents={1_000_000} currency="USD" />
    </QueryClientProvider>,
  )
}

describe('LowerPriceCard', () => {
  it('blocks a higher price without calling the API', async () => {
    let called = false
    server.use(http.post('*/api/v1/studio/products/:id/listing/lower-price', () => {
      called = true
      return HttpResponse.json({ product: studioProduct() })
    }))
    setup()
    await userEvent.click(screen.getByRole('button', { name: 'Lower price' }))
    await userEvent.type(screen.getByLabelText(/New asking price/), '12000')
    await userEvent.click(screen.getByRole('button', { name: 'Confirm new price' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(/lower than the current/)
    expect(called).toBe(false)
  })

  it('sends cents and confirms', async () => {
    let body: unknown
    server.use(http.post('*/api/v1/studio/products/:id/listing/lower-price', async ({ request }) => {
      body = await request.json()
      return HttpResponse.json({ product: studioProduct() })
    }))
    setup()
    await userEvent.click(screen.getByRole('button', { name: 'Lower price' }))
    await userEvent.type(screen.getByLabelText(/New asking price/), '9,000')
    await userEvent.click(screen.getByRole('button', { name: 'Confirm new price' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Price lowered to $9,000.00')
    expect(body).toEqual({ askingPriceCents: 900_000, currency: 'USD' })
  })
})
