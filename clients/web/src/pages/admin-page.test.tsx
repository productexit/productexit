import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { signedIn, testSession, testUser } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

const buyerId = '6f1c1d3e-0000-4000-8000-000000000002'

const people = {
  users: [
    {
      id: testUser.id,
      email: testUser.email,
      displayName: 'Test Seller',
      platformRole: 'admin' as const,
      createdAt: '2026-01-01T00:00:00Z',
    },
    {
      id: buyerId,
      email: 'buyer@example.com',
      displayName: 'Buyer',
      platformRole: 'user' as const,
      createdAt: '2026-02-01T00:00:00Z',
    },
  ],
  total: 2,
}

const adminSession = { ...testSession, user: { ...testUser, platformRole: 'admin' as const } }

describe('admin portal', () => {
  it('hides the portal from a user', async () => {
    server.use(signedIn)
    renderApp('/')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: /Test Seller/ }))
    expect(screen.queryByRole('menuitem', { name: 'Admin portal' })).not.toBeInTheDocument()
  })

  it('tells a signed-in user the portal is closed', async () => {
    server.use(signedIn)
    renderApp('/admin')
    expect(await screen.findByRole('heading', { name: 'Admin' })).toBeInTheDocument()
    expect(screen.getByText(/doesn't have the admin role/)).toBeInTheDocument()
  })

  it('lists people from the name menu and grants a role', async () => {
    const bodies: unknown[] = []
    let buyerRole: 'user' | 'support' = 'user'
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json(adminSession)),
      http.get('*/api/v1/admin/users', () =>
        HttpResponse.json({
          ...people,
          users: people.users.map((person) => (person.id === buyerId ? { ...person, platformRole: buyerRole } : person)),
        }),
      ),
      http.patch('*/api/v1/admin/users/:id', async ({ request }) => {
        const body = await request.json()
        bodies.push(body)
        buyerRole = 'support'
        return HttpResponse.json({
          user: { ...people.users[1], platformRole: 'support' },
        })
      }),
    )
    renderApp('/')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: /Test Seller/ }))
    await user.click(screen.getByRole('menuitem', { name: 'Admin portal' }))

    expect(await screen.findByRole('heading', { name: 'Admin' })).toBeInTheDocument()
    expect(screen.getByText('buyer@example.com')).toBeInTheDocument()
    expect(screen.getByText('2 accounts')).toBeInTheDocument()

    await user.selectOptions(screen.getByLabelText('Role for Buyer'), 'support')
    await waitFor(() => expect(bodies).toEqual([{ platformRole: 'support' }]))
    expect(screen.getByLabelText('Role for Buyer')).toHaveValue('support')
  })
})
