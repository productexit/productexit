import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it } from 'vitest'
import { studioProduct } from '../../test/mocks/fixtures'
import { settingsWith, signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { savePrefill } from '../valuation/prefill'
import type { ValuationInputs } from '../valuation/schemas'

function open({ channels = false } = {}) {
  const created: unknown[] = []
  const stats: unknown[] = []
  server.use(
    signedIn,
    settingsWith({ channelListingsEnabled: channels }),
    http.post('*/api/v1/studio/products', async ({ request }) => {
      created.push(await request.json())
      return HttpResponse.json({ product: studioProduct() }, { status: 201 })
    }),
    http.put('*/api/v1/studio/products/:id/stats', async ({ request }) => {
      stats.push(await request.json())
      return HttpResponse.json({ product: studioProduct() })
    }),
  )
  renderApp('/studio/listings/new')
  return { user: userEvent.setup(), created, stats }
}

async function choose(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(await screen.findByRole('radio', { name }))
  await user.click(screen.getByRole('button', { name: 'Continue' }))
}

const prefill: ValuationInputs = {
  mrrCents: 500_000, ttmRevenueCents: 5_000_000, growthBps: 200, monthlyChurnBps: 300, profitMarginBps: 5_000, topCustomerShareBps: 1_000,
  ownerHoursPerWeek: 10, ageMonths: 24, category: 'finance', revenueVerified: false,
}

afterEach(() => sessionStorage.clear())

describe('billing model', () => {
  it('lists a free product with no billing', async () => {
    const { user, created } = open()
    await choose(user, 'Other software')
    await user.type(screen.getByLabelText('Name'), 'Kitbox')
    await user.type(screen.getByRole('combobox', { name: 'Category' }), 'productivity{Enter}')
    const billing = screen.getByLabelText('Billing model')
    expect(within(billing).getByRole('option', { name: 'One-time purchase' })).toBeInTheDocument()
    await user.selectOptions(billing, 'None (free)')
    await user.click(screen.getByRole('button', { name: 'Create listing' }))
    await waitFor(() => expect(created[0]).toMatchObject({ billingModel: 'none' }))
  })
})

describe('what are you selling', () => {
  it('offers each kind with a hint, and no channels while they are off', async () => {
    const { user } = open()
    const group = await screen.findByRole('group', { name: 'What are you selling?' })
    expect(group).toBeInTheDocument()
    expect(screen.getAllByRole('radio')).toHaveLength(6)
    expect(screen.getByRole('radio', { name: 'Whole company' })).toHaveAccessibleDescription(/sold as shares by default/)
    expect(screen.queryByRole('radio', { name: 'YouTube channel' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Continue' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Choose what you are selling.')
    expect(screen.getAllByRole('radio')[0]).toHaveFocus()
  })

  it('moves focus to each new step and back to the choice', async () => {
    const { user } = open()
    await choose(user, 'Mobile app')
    expect(screen.getByRole('heading', { name: 'Start from its website' })).toHaveFocus()
    expect(screen.getByLabelText('Its website (optional)')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Continue without a website' }))
    expect(screen.getByRole('heading', { name: 'Details' })).toHaveFocus()
    await user.type(screen.getByLabelText('Name'), 'Tally')

    // Changing the type keeps what was typed.
    await user.click(screen.getByRole('button', { name: 'Change what you are selling' }))
    expect(screen.getByRole('radio', { name: 'Mobile app' })).toHaveFocus()
    await choose(user, 'API')
    expect(screen.getByLabelText('Name')).toHaveValue('Tally')
    expect(screen.getByText('API')).toBeInTheDocument()
  })

  it('goes straight to the details for other software, and sends the type', async () => {
    const { user, created } = open()
    await choose(user, 'Other software')
    await user.type(screen.getByLabelText('Name'), 'Desk tool')
    await user.type(screen.getByRole('combobox', { name: 'Category' }), 'finance{Enter}')
    await user.click(screen.getByRole('button', { name: 'Create listing' }))
    await waitFor(() => expect(created[0]).toMatchObject({ assetType: 'other', name: 'Desk tool', category: 'finance' }))
  })

  it('asks a channel only what applies to it', async () => {
    savePrefill(prefill)
    const { user, created, stats } = open({ channels: true })
    await choose(user, 'YouTube channel')
    for (const label of ['Website', 'Billing model', 'Stage', 'Tech stack']) expect(screen.queryByLabelText(label)).not.toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: 'Category' })).toHaveValue('Media')
    expect(screen.getByLabelText('Tagline')).toHaveAccessibleDescription(/what the channel covers/)
    await user.type(screen.getByLabelText('Channel name'), 'Quiet Money')
    await user.click(screen.getByRole('button', { name: 'Create listing' }))
    await waitFor(() =>
      expect(created[0]).toEqual({
        assetType: 'social_channel', name: 'Quiet Money', tagline: '', description: '', category: 'media',
        billingModel: 'subscription', stage: 'pre_revenue', techStack: [], websiteUrl: '',
      }),
    )
    expect(await screen.findByRole('heading', { name: /Ready to list/ })).toBeInTheDocument()
    // The calculator's SaaS figures are not about a channel.
    expect(stats).toEqual([])
    expect(sessionStorage.length).toBeGreaterThan(0)
  })

  it('still carries the valuation figures into a software listing', async () => {
    savePrefill(prefill)
    const { user, created, stats } = open()
    await choose(user, 'Web app or SaaS')
    await user.click(screen.getByRole('button', { name: 'Enter details manually' }))
    expect(screen.getByRole('combobox', { name: 'Category' })).toHaveValue('Finance')
    expect(screen.getByLabelText('Stage')).toHaveValue('post_revenue')
    expect(screen.getByLabelText('Tagline')).toHaveAccessibleDescription(/what it is and who it’s for/)
    await user.type(screen.getByLabelText('Name'), 'Ledgerly')
    await user.click(screen.getByRole('button', { name: 'Create listing' }))
    await waitFor(() => expect(stats[0]).toMatchObject({ mrrCents: 500_000 }))
    expect(created[0]).toMatchObject({ assetType: 'web_app', stage: 'post_revenue' })
  })
})
