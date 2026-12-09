import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const adminSession = { ...testSession, user: { ...testUser, platformRole: 'admin' as const } }

describe('admin category pages', () => {
  it('validates, saves and shows server errors', async () => {
    let body: unknown
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json(adminSession)),
      http.get('*/api/v1/admin/queues', () =>
        HttpResponse.json({ pendingReview: 0, openFlags: 0, openDisputes: 0, openReports: 0, openReviewReports: 0, boostsToReview: 0, boostsNeedRefund: 0 })),
      http.get('*/api/v1/categories', () =>
        HttpResponse.json({ categories: [{ category: 'finance', label: 'Finance', intro: 'Old intro', listings: 2 }] })),
      http.put('*/api/v1/admin/categories/finance', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json({ error: { code: 'BAD', message: 'Nope.' } }, { status: 400 })
      }),
    )
    const user = userEvent.setup()
    renderApp('/admin/categories')
    await user.click(await screen.findByRole('button', { name: 'Edit Finance' }))
    const box = screen.getByLabelText('Intro')
    await user.clear(box)
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByText('Intro is required.')).toBeInTheDocument()
    await user.type(box, 'New intro')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByText('Nope.')).toBeInTheDocument()
    expect(body).toEqual({ intro: 'New intro' })
  })
})
