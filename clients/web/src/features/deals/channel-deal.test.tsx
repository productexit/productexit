import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { channelProduct, deal, dealId, listedProduct, productId } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const room = (overrides: Record<string, unknown>) => {
  server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ status: 'awaiting_signatures', ...overrides }) })))
  renderApp(`/deals/${dealId}`)
}

describe('a deal for a channel', () => {
  it('offers no earnout', async () => {
    room({ assetType: 'social_channel' })
    expect(await screen.findByRole('heading', { name: 'Support after close' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Earnout' })).not.toBeInTheDocument()
  })

  it('still offers one for software', async () => {
    room({})
    expect(await screen.findByRole('heading', { name: 'Earnout' })).toBeInTheDocument()
  })
})

describe('countering an offer on a channel', () => {
  async function counter(product: unknown) {
    server.use(signedIn, http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product })))
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Counter' }))
    return { user, dialog: within(await screen.findByRole('dialog')) }
  }

  it('needs at least 14 days of inspection and says why', async () => {
    const live = listedProduct()
    const { user, dialog } = await counter(channelProduct({ column: 'listed', listing: live.listing, offers: live.offers }))
    const days = dialog.getByLabelText(/Inspection period/)
    expect(days).toHaveAccessibleDescription(/at least 14 days.*wait 7 days/)
    await user.type(days, '13')
    expect(dialog.getByRole('button', { name: 'Send counter-offer' })).toBeDisabled()
    await user.clear(days)
    await user.type(days, '14')
    expect(dialog.getByRole('button', { name: 'Send counter-offer' })).toBeEnabled()
  })

  it('keeps 7 days for software', async () => {
    const { user, dialog } = await counter(listedProduct())
    await user.type(dialog.getByLabelText(/Inspection period/), '7')
    expect(dialog.getByRole('button', { name: 'Send counter-offer' })).toBeEnabled()
    expect(dialog.queryByText(/at least 14 days/)).not.toBeInTheDocument()
  })
})
