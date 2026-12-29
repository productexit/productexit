import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { beforeEach, describe, expect, it } from 'vitest'
import { testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { hourLabel, localWeeklyTime } from './weekly-time'

const id = '0b8f7a52-6c1d-4f3e-9a55-1c2d3e4f5a6b'
const digest = { kind: 'weekly_digest', enabled: true, weekday: 1, hour: 9, recipients: 42 }
const reports = { kind: 'listing_weekly_report', enabled: true, weekday: 1, hour: 9, recipients: 1 }
const queued = { id, kind: 'weekly_digest', sendAt: '2027-01-06T15:00:00Z', status: 'scheduled', recipients: 0, note: '', finishedAt: null }

describe('admin weekly emails', () => {
  let state: { emails: unknown[]; sends: unknown[] }
  beforeEach(() => {
    state = { emails: [digest, reports], sends: [] }
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole: 'admin' } })),
      http.get('*/api/v1/admin/newsletter', () => HttpResponse.json({ nextIssueRecipients: 42, lastIssue: null, sources: [] })),
      http.get('*/api/v1/admin/weekly-emails', () => HttpResponse.json(state)),
    )
  })

  it('changes the weekly time and warns that the site promises Mondays', async () => {
    let sent: unknown
    server.use(
      http.put('*/api/v1/admin/weekly-emails/weekly_digest/schedule', async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json({ ...state, emails: [{ ...digest, weekday: 3, hour: 14 }, reports] })
      }),
    )
    renderApp('/admin/newsletter')
    const user = userEvent.setup()
    const form = within(await screen.findByRole('form', { name: 'Weekly digest: weekly time' }))
    expect(form.queryByRole('note')).not.toBeInTheDocument()
    await user.selectOptions(form.getByLabelText('Day'), 'Wednesday')
    await user.selectOptions(form.getByLabelText('Time (UTC)'), '2:00 PM')
    expect(form.getByRole('note')).toHaveTextContent('every Monday')
    await user.click(form.getByRole('button', { name: 'Save' }))
    expect(await form.findByRole('status')).toHaveTextContent('Saved')
    expect(sent).toEqual({ enabled: true, weekday: 3, hour: 14 })
  })

  it('queues one in the reader’s time, shows a refusal, and cancels with focus kept', async () => {
    const sent: { sendAt: string }[] = []
    server.use(
      http.post('*/api/v1/admin/weekly-emails/weekly_digest/sends', async ({ request }) => {
        sent.push((await request.json()) as { sendAt: string })
        if (sent.length === 1) return HttpResponse.json({ error: { code: 'CONFLICT', message: 'Already queued for that day.' } }, { status: 409 })
        state.sends = [queued]
        return HttpResponse.json(queued, { status: 201 })
      }),
      http.delete(`*/api/v1/admin/weekly-emails/sends/${id}`, () => {
        state.sends = [{ ...queued, status: 'cancelled', finishedAt: '2027-01-02T00:00:00Z' }]
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/admin/newsletter')
    const user = userEvent.setup()
    const form = within(await screen.findByRole('form', { name: 'Weekly digest: queue one' }))
    fireEvent.change(form.getByLabelText('Date and time (your time)'), { target: { value: '2027-01-06T08:00' } })
    await user.click(form.getByRole('button', { name: 'Queue' }))
    expect(await form.findByRole('alert')).toHaveTextContent('Already queued for that day.')
    await user.click(form.getByRole('button', { name: 'Queue' }))
    expect(await form.findByRole('status')).toHaveTextContent('Queued for Jan 6, 2027')
    expect(sent[1]?.sendAt).toBe(new Date(2027, 0, 6, 8).toISOString())

    await user.click(await screen.findByRole('button', { name: /^Cancel the Weekly digest/ }))
    expect(await screen.findByRole('cell', { name: 'Cancelled' })).toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Queued and recent' })).toHaveFocus())
  })

  it('sends a test, and says why nothing went out', async () => {
    state.sends = [{ ...queued, status: 'sent', note: 'There were no new listings or sales to send.', finishedAt: '2027-01-06T15:00:00Z' }]
    server.use(
      http.post('*/api/v1/admin/weekly-emails/listing_weekly_report/test', () => HttpResponse.json({ sentTo: 'me@example.com', sample: true })),
    )
    renderApp('/admin/newsletter')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Send me a test of a seller report' }))
    expect(await screen.findByText(/Test sent to me@example.com. No listing is published, so it has sample data/)).toBeInTheDocument()
    const row = screen.getByRole('row', { name: /Weekly digest/ })
    expect(row).toHaveTextContent('Nothing sent')
    expect(row).toHaveTextContent('no new listings or sales')
  })

  it('writes hours and weekly times', () => {
    expect([0, 9, 12, 23].map(hourLabel)).toEqual(['12:00 AM', '9:00 AM', '12:00 PM', '11:00 PM'])
    const monday = new Date(Date.UTC(2027, 0, 4, 9)).toLocaleString('en-US', { weekday: 'long', hour: 'numeric', minute: '2-digit' })
    expect(localWeeklyTime(1, 9, new Date(Date.UTC(2026, 11, 29)))).toBe(monday)
  })
})
