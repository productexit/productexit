import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { clearPrefill, prefillStats, readPrefill } from './prefill'

const result = {
  version: 'v1',
  lowCents: 9_600_000,
  midCents: 12_000_000,
  highCents: 15_000_000,
  multipleRevenue: 2.5,
  multipleProfit: 3.9,
  baseMultiple: 2.8,
  factors: [
    { label: 'Low churn', delta: 0.4 },
    { label: 'Heavy owner workload', delta: -0.4 },
  ],
}

async function fillAndSubmit(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText('Monthly recurring revenue (MRR)'), '4000')
  await user.type(screen.getByLabelText('Monthly churn'), '2.5')
  await user.type(screen.getByLabelText('Profit margin'), '40')
  await user.type(screen.getByLabelText('Business age (months)'), '30')
  await user.type(screen.getByLabelText('Owner hours per week'), '10')
  await user.type(screen.getByLabelText('Largest customer’s share of revenue'), '12')
  await user.click(screen.getByRole('button', { name: 'Estimate my value' }))
}

describe('valuation calculator', () => {
  it('values a business without an account and explains the factors', async () => {
    const bodies: unknown[] = []
    server.use(
      http.post('*/api/v1/valuation', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ result })
      }),
    )
    renderApp('/valuation')
    const user = userEvent.setup()
    expect(await screen.findByRole('heading', { level: 1, name: 'What is my SaaS worth?' })).toBeInTheDocument()
    expect(screen.getByText(/not financial advice/i)).toBeInTheDocument()

    await fillAndSubmit(user)
    const card = await screen.findByTestId('valuation-result')
    expect(card).toHaveTextContent('$96,000')
    expect(card).toHaveTextContent('$150,000')
    expect(card).toHaveTextContent('2.5×')
    expect(card).toHaveTextContent('3.9×')
    expect(card).toHaveTextContent('Low churn')
    expect(card).toHaveTextContent('+0.4×')
    expect(card).toHaveTextContent('−0.4×')

    // Inputs go as cents and basis points.
    expect(bodies[0]).toMatchObject({
      mrrCents: 400_000, ttmRevenueCents: 0, monthlyChurnBps: 250, profitMarginBps: 4000,
      ageMonths: 30, ownerHoursPerWeek: 10, topCustomerShareBps: 1200, growthBps: 0, category: '', revenueVerified: false,
    })
  })

  it('checks the form before asking the server', async () => {
    let calls = 0
    server.use(http.post('*/api/v1/valuation', () => { calls++; return HttpResponse.json({ result }) }))
    renderApp('/valuation')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Estimate my value' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Enter your monthly recurring revenue')
    await user.type(screen.getByLabelText('Monthly recurring revenue (MRR)'), '100')
    await user.type(screen.getByLabelText('Monthly churn'), '150')
    await user.click(screen.getByRole('button', { name: 'Estimate my value' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Monthly churn must be between 0% and 100%')
    expect(calls).toBe(0)
  })

  it('emails the report only when asked, and keeps the figures for the listing form', async () => {
    const reports: unknown[] = []
    server.use(
      http.post('*/api/v1/valuation', () => HttpResponse.json({ result })),
      http.post('*/api/v1/valuation/report', async ({ request }) => {
        reports.push(await request.json())
        return HttpResponse.json({ result }, { status: 202 })
      }),
    )
    renderApp('/valuation')
    const user = userEvent.setup()
    await screen.findByRole('heading', { level: 1, name: 'What is my SaaS worth?' })
    await fillAndSubmit(user)
    await screen.findByTestId('valuation-result')
    expect(reports).toHaveLength(0)

    await user.type(screen.getByLabelText('Email'), 'founder@example.com')
    await user.click(screen.getByRole('checkbox', { name: /weekly digest/ }))
    await user.click(screen.getByRole('button', { name: 'Email me the report' }))
    expect(await screen.findByText(/on its way to founder@example.com/)).toHaveTextContent('open the link in our other email')
    expect(reports[0]).toMatchObject({ email: 'founder@example.com', consentMarketing: false, subscribeDigest: true, inputs: { mrrCents: 400_000 } })

    clearPrefill()
    await user.click(screen.getByRole('button', { name: 'List your SaaS' }))
    // Signed out: heads to signup, with the figures saved for the new-listing form.
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Create your account' })).toBeInTheDocument())
    expect(readPrefill()).toMatchObject({ mrrCents: 400_000, monthlyChurnBps: 250 })
    clearPrefill()
  })

  it('goes straight to the new listing when signed in', async () => {
    server.use(signedIn, http.post('*/api/v1/valuation', () => HttpResponse.json({ result })))
    renderApp('/valuation')
    const user = userEvent.setup()
    await screen.findByRole('heading', { level: 1, name: 'What is my SaaS worth?' })
    await fillAndSubmit(user)
    await screen.findByTestId('valuation-result')
    await waitFor(() => expect(screen.getByRole('button', { name: 'List your SaaS' })).toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: 'List your SaaS' }))
    expect(await screen.findByRole('heading', { name: 'New listing' })).toBeInTheDocument()
    clearPrefill()
  })
})

describe('prefill', () => {
  it('turns calculator inputs into a stats body', () => {
    const body = prefillStats(
      { ttmRevenueCents: 0, mrrCents: 400_000, growthBps: 0, monthlyChurnBps: 250, profitMarginBps: 0, ageMonths: 24, ownerHoursPerWeek: 5, topCustomerShareBps: 0, category: 'finance', revenueVerified: false },
      new Date('2026-11-24T12:00:00Z'),
    )
    expect(body).toMatchObject({ mrrCents: 400_000, trailingRevenueCents: null, churnBps: 250, startedOn: '2024-11-24' })
  })
})
