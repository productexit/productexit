import { screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

const plan = (key: string, interval: string, amountCents: number, grants: string) => ({
  key, name: key, description: '', kind: 'subscription', amountCents, currency: 'usd', interval, active: true, synced: true,
  metadata: { subject: 'user', grants },
})

describe('pricing', () => {
  it('compares Free and Pro and prices the plans from the catalog', async () => {
    server.use(
      http.get('*/api/v1/billing/products', () =>
        HttpResponse.json({ products: [plan('buyer_pro_monthly', 'month', 4900, 'buyer_pro'), plan('other', 'month', 100, 'other')] }),
      ),
    )
    renderApp('/pricing')
    expect(await screen.findByText('$49.00')).toBeInTheDocument()
    expect(screen.queryByText('$1.00')).not.toBeInTheDocument()
    expect(await screen.findByRole('row', { name: /Watchlist 25 listings Unlimited/ })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /New listings After 48 hours 48 hours early/ })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Sign in to subscribe' })).toBeInTheDocument()
  })
})
