import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it, vi } from 'vitest'
import { channelProduct, channelReview, listedProduct, productId, studioProduct } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

function open(product: unknown) {
  server.use(signedIn, http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product })))
  renderApp(`/studio/listings/${productId}`)
  return userEvent.setup()
}

const step = async (title: RegExp) => (await screen.findByText(title)).closest('li')!
const approved = channelReview({ status: 'approved', decidedAt: '2026-11-12T00:30:00Z' })

describe('a channel in the Studio', () => {
  it('leaves out everything about software', async () => {
    open(channelProduct({ suggestedRange: { lowCents: 1, midCents: 2, highCents: 3, factors: [], verified: false } }))
    expect(await screen.findByRole('button', { name: 'Edit channel details' })).toBeInTheDocument()
    for (const name of ['Edit stats', 'Edit tech & infrastructure', 'Edit connected sources']) {
      expect(screen.queryByRole('button', { name })).not.toBeInTheDocument()
    }
    expect(screen.queryByRole('heading', { name: 'Sale types' })).not.toBeInTheDocument()
    expect(screen.queryByTestId('suggested-range')).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Valuation report' })).not.toBeInTheDocument()
    expect(screen.queryByText(/MRR|domain/i)).not.toBeInTheDocument()
    expect(screen.getByText(/Based on \$1,420 a month in channel revenue/)).toBeInTheDocument()
  })

  it('saves the details from the checklist and returns focus to the step', async () => {
    const bodies: unknown[] = []
    server.use(
      http.put('*/api/v1/studio/products/:id/channel', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ product: channelProduct() })
      }),
    )
    const empty = channelProduct({ channel: null, readiness: [{ key: 'channel_details', done: false, detail: 'Channel link', optional: false }] })
    const user = open(empty)
    const row = await step(/Add the channel’s details/)
    await user.click(within(row).getByRole('button', { name: 'Start' }))
    await user.type(within(row).getByLabelText('Channel link'), 'https://www.youtube.com/@quietmoney')
    await user.type(within(row).getByLabelText('Niche'), 'Finance')
    await user.type(within(row).getByLabelText('Subscribers'), '48,200')
    await user.type(within(row).getByLabelText('Monthly views'), '310000')
    await user.type(within(row).getByLabelText('Monthly revenue'), '1,420.50')
    await user.type(within(row).getByLabelText('Monthly profit (optional)'), '-20')
    await user.click(within(within(row).getByRole('group', { name: /Partner Program/ })).getByRole('radio', { name: 'Yes' }))
    await user.click(within(within(row).getByRole('group', { name: /Brand Account/ })).getByRole('radio', { name: 'No' }))
    await user.selectOptions(within(row).getByLabelText('Active strikes'), '1')
    await user.click(within(row).getByRole('button', { name: 'Save' }))
    await waitFor(() =>
      expect(bodies).toEqual([{
        platform: 'youtube', channelUrl: 'https://www.youtube.com/@quietmoney', niche: 'Finance', subscribers: 48_200, monthlyViews: 310_000,
        monetized: true, brandAccount: false, activeStrikes: 1, contentNotes: '', monthlyRevenueCents: 142_050, monthlyProfitCents: -2_000,
      }]),
    )
    await waitFor(() => expect(within(row).getByRole('button', { name: 'Edit' })).toHaveFocus())
  })

  it('locks the link, revenue and account answers on a live listing', async () => {
    const live = listedProduct()
    const user = open(channelProduct({ column: 'listed', listing: live.listing, channelReview: approved }))
    await user.click(await screen.findByRole('button', { name: 'Edit channel details' }))
    expect(screen.getByLabelText('Channel link')).toBeDisabled()
    expect(screen.getByLabelText('Monthly revenue')).toBeDisabled()
    expect(within(screen.getByRole('group', { name: /Brand Account/ })).getByRole('radio', { name: 'Yes' })).toBeDisabled()
    expect(screen.getByLabelText('Subscribers')).toBeEnabled()
    expect(screen.queryByText(/ends your current revenue review/)).not.toBeInTheDocument()
  })
})

describe('revenue review', () => {
  const file = (name: string, type = 'text/csv') => new File(['a,b'], name, { type })

  it('sends the files and period, then shows it is waiting', async () => {
    // jsdom's FormData can't be read back from the request, so watch what goes into it.
    const append = vi.spyOn(FormData.prototype, 'append')
    server.use(
      http.post('*/api/v1/studio/products/:id/channel/revenue-review', () =>
        HttpResponse.json({ product: channelProduct({ channelReview: channelReview() }) })),
    )
    const user = open(channelProduct())
    const row = await step(/Get your revenue reviewed/)
    await user.click(within(row).getByRole('button', { name: 'Upload' }))
    expect(within(row).getByText(/Only Product Exit staff see these files/)).toBeInTheDocument()

    const input = within(row).getByLabelText('Revenue exports')
    await user.upload(input, [file('adsense.csv'), file('studio.png', 'image/png')])
    await user.click(within(row).getByRole('button', { name: 'Remove studio.png' }))
    expect(input).toHaveFocus()
    await user.type(within(row).getByLabelText('From'), '2026-08-01')
    await user.type(within(row).getByLabelText('To'), '2026-10-31')
    await user.click(within(row).getByRole('button', { name: 'Send for review' }))

    const waiting = await within(row).findByRole('heading', { name: 'Waiting for our team' })
    await waitFor(() => expect(waiting).toHaveFocus())
    expect(append.mock.calls.map(([name, value]) => [name, value instanceof File ? value.name : value])).toEqual([
      ['files', 'adsense.csv'], ['periodFrom', '2026-08-01'], ['periodTo', '2026-10-31'],
    ])
    append.mockRestore()
    expect(within(row).getByText('Period: Aug 1, 2026 to Oct 31, 2026')).toBeInTheDocument()
  })

  it('refuses more than five files and other kinds', async () => {
    const user = open(channelProduct())
    await user.click(await screen.findByRole('button', { name: 'Edit revenue review' }))
    const input = screen.getByLabelText('Revenue exports')
    await user.upload(input, Array.from({ length: 6 }, (_, i) => file(`${i}.csv`)))
    expect(screen.getByRole('alert')).toHaveTextContent('Send at most 5 files.')
    await userEvent.setup({ applyAccept: false }).upload(input, file('notes.docx', ''))
    expect(screen.getByRole('alert')).toHaveTextContent('Use PDF, CSV, PNG, JPEG or WebP files')
    expect(screen.queryByRole('list', { name: 'Files to send' })).not.toBeInTheDocument()
  })

  it('withdraws a pending review', async () => {
    server.use(
      http.delete('*/api/v1/studio/products/:id/channel/revenue-review', () =>
        HttpResponse.json({ product: channelProduct({ channelReview: channelReview({ status: 'withdrawn' }) }) })),
    )
    const user = open(channelProduct({ channelReview: channelReview() }))
    await user.click(await screen.findByRole('button', { name: 'Edit revenue review' }))
    await user.click(screen.getByRole('button', { name: 'Withdraw' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Withdrawn' })).toHaveFocus())
    expect(screen.getByRole('button', { name: 'Send for review' })).toBeInTheDocument()
  })

  it.each([
    ['declined', { reason: 'The export is for another channel.' }, 'Declined', /another channel/],
    ['superseded', {}, 'Needs a new review', /changed after the last review/],
  ])('lets the seller send again after it is %s', async (status, extra, heading, text) => {
    const user = open(channelProduct({ channelReview: channelReview({ status, ...extra }) }))
    await user.click(await screen.findByRole('button', { name: 'Edit revenue review' }))
    expect(screen.getByRole('heading', { name: heading })).toBeInTheDocument()
    expect(screen.getByText(text)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Send for review' })).toBeInTheDocument()
  })

  it('says when staff reviewed it, and takes newer exports', async () => {
    const user = open(channelProduct({ channelReview: approved }))
    await user.click(await screen.findByRole('button', { name: 'Edit revenue review' }))
    expect(screen.getByRole('heading', { name: 'Reviewed by staff on Nov 12, 2026' })).toBeInTheDocument()
    expect(screen.queryByLabelText('Revenue exports')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Send newer exports' }))
    expect(screen.getByLabelText('Revenue exports')).toHaveFocus()
  })
})

describe('the type of a software listing', () => {
  it('changes on a draft, never to a channel', async () => {
    const bodies: unknown[] = []
    server.use(
      http.patch('*/api/v1/studio/products/:id', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ product: studioProduct({ assetType: 'company' }) })
      }),
    )
    const user = open(studioProduct())
    await user.click(await screen.findByRole('button', { name: 'Edit name and details' }))
    const type = screen.getByLabelText('What you’re selling')
    expect(within(type).queryByRole('option', { name: 'YouTube channel' })).not.toBeInTheDocument()
    await user.selectOptions(type, 'company')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies[0]).toMatchObject({ assetType: 'company', billingModel: 'subscription' }))
  })

  it('is fixed and not sent while live', async () => {
    const bodies: Record<string, unknown>[] = []
    server.use(
      http.patch('*/api/v1/studio/products/:id', async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>)
        return HttpResponse.json({ product: listedProduct() })
      }),
    )
    const user = open(listedProduct())
    await user.click(await screen.findByRole('button', { name: 'Edit name and details' }))
    expect(screen.queryByLabelText('What you’re selling')).not.toBeInTheDocument()
    expect(screen.getByText(/can’t change while you’re listed/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).not.toHaveProperty('assetType')
  })
})
