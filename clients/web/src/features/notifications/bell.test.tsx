import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const when = new Date(Date.now() - 5 * 60_000).toISOString()
const notification = (n: number, over: Record<string, unknown> = {}) => ({
  id: `6f1c1d3e-0000-4000-8000-00000000000${n}`,
  kind: 'offer_received',
  title: `Alex offered $${n},000`,
  body: 'Acme Analytics',
  link: '/studio/offers',
  readAt: null,
  createdAt: when,
  ...over,
})

describe('notification bell', () => {
  it('shows the unread count, lists notifications and marks them read', async () => {
    const reads: unknown[] = []
    let unread = 2
    server.use(
      signedIn,
      http.get('*/api/v1/me/notifications/unread-count', () => HttpResponse.json({ count: unread })),
      http.get('*/api/v1/me/notifications', () =>
        HttpResponse.json({ notifications: [notification(1), notification(2, { readAt: when })], nextCursor: '' }),
      ),
      http.post('*/api/v1/me/notifications/read', async ({ request }) => {
        reads.push(await request.json())
        unread = 0
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/')
    const user = userEvent.setup()

    await user.click(await screen.findByRole('button', { name: 'Notifications, 2 unread' }))
    const dialog = await screen.findByRole('dialog', { name: 'Notifications' })
    expect(await screen.findByText(/Alex offered \$1,000/)).toBeInTheDocument()
    expect(dialog).toHaveTextContent('Unread: Alex offered $1,000')
    expect(dialog).not.toHaveTextContent('Unread: Alex offered $2,000')

    await user.click(screen.getByRole('button', { name: 'Mark all as read' }))
    await waitFor(() => expect(reads).toEqual([{ all: true }]))
    expect(await screen.findByRole('button', { name: 'Notifications' })).toBeInTheDocument()
  })

  it('marks one read and follows its link', async () => {
    const reads: unknown[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/me/notifications/unread-count', () => HttpResponse.json({ count: 1 })),
      http.get('*/api/v1/me/notifications', () => HttpResponse.json({ notifications: [notification(1)], nextCursor: '' })),
      http.post('*/api/v1/me/notifications/read', async ({ request }) => {
        reads.push(await request.json())
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/')
    const user = userEvent.setup()

    await user.click(await screen.findByRole('button', { name: 'Notifications, 1 unread' }))
    const link = await screen.findByRole('link', { name: /Alex offered \$1,000/ })
    expect(link).toHaveAttribute('href', '/studio/offers')
    await user.click(link)
    await waitFor(() => expect(reads).toEqual([{ ids: ['6f1c1d3e-0000-4000-8000-000000000001'] }]))
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Notifications' })).not.toBeInTheDocument())
  })

  it('says so when there is nothing yet', async () => {
    server.use(signedIn)
    renderApp('/')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Notifications' }))
    expect(await screen.findByText(/Nothing yet/)).toBeInTheDocument()
  })
})
