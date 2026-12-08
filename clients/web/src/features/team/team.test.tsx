import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { beforeEach, describe, expect, it } from 'vitest'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import type { BillingProduct } from '../billing/api'
import { seatAddOnsOnSale, seatsOf, type TeamState } from './api'

beforeEach(() => sessionStorage.clear())

const base: TeamState = {
  role: 'none', proActive: true, seats: 3, used: 1, members: [], invites: [], ownerName: '', active: false, joinedAt: null,
}

const seatAddOn: BillingProduct = {
  key: 'pro_seat', name: 'Extra seat', description: '', kind: 'subscription', amountCents: 1500, currency: 'usd',
  interval: 'month', active: true, synced: true, metadata: { subject: 'user', grants: 'buyer_pro_seat', seats: 2 },
}

describe('team seats', () => {
  it('reads seats from catalog metadata', () => {
    expect(seatsOf({ seats: 5 })).toBe(5)
    expect(seatsOf({})).toBe(1)
    expect(seatsOf({ seats: 'x' })).toBe(1)
  })

  it('lets an owner invite, revoke and remove, and offers seat add-ons', async () => {
    let state: TeamState = {
      ...base,
      role: 'owner',
      used: 2,
      members: [{ userId: 'a0000000-0000-4000-8000-000000000001', displayName: 'Sam Lee', joinedAt: '2026-11-20T00:00:00Z', active: true }],
    }
    const calls: string[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/me/team', () => HttpResponse.json({ team: state })),
      http.get('*/api/v1/billing/products', () => HttpResponse.json({ products: [seatAddOn] })),
      http.post('*/api/v1/me/team/invites', async ({ request }) => {
        const body = (await request.json()) as { email: string }
        calls.push(`invite ${body.email}`)
        const invite = { id: 'b0000000-0000-4000-8000-000000000001', email: body.email, createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-08T00:00:00Z' }
        state = { ...state, used: 3, invites: [invite] }
        return HttpResponse.json({ invite }, { status: 201 })
      }),
      http.delete('*/api/v1/me/team/invites/:id', () => {
        calls.push('revoke')
        state = { ...state, used: 2, invites: [] }
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/account/team')
    const user = userEvent.setup()
    expect(await screen.findByText('2 of 3 seats used, including yours.')).toBeInTheDocument()
    expect(screen.getByText('Sam Lee')).toBeInTheDocument()
    expect(await screen.findByText(/Extra seat/)).toBeInTheDocument()

    await user.type(screen.getByLabelText('Invite by email'), 'pat@example.com')
    await user.click(screen.getByRole('button', { name: 'Send invitation' }))
    await waitFor(() => expect(calls).toEqual(['invite pat@example.com']))
    expect(await screen.findByText('3 of 3 seats used, including yours.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Send invitation' })).toBeDisabled()

    await user.click(await screen.findByRole('button', { name: 'Revoke invitation to pat@example.com' }))
    await waitFor(() => expect(calls).toEqual(['invite pat@example.com', 'revoke']))
  })

  it('offers only seat add-ons that can be bought', () => {
    const unsynced = { ...seatAddOn, key: 'seat_unsynced', synced: false }
    const inactive = { ...seatAddOn, key: 'seat_off', active: false }
    const byKey = { ...seatAddOn, key: 'buyer_pro_seat', metadata: { subject: 'user' } }
    const pro = { ...seatAddOn, key: 'pro_m', metadata: { subject: 'user', grants: 'buyer_pro' } }
    expect(seatAddOnsOnSale([seatAddOn, unsynced, inactive, byKey, pro]).map((p) => p.key)).toEqual(['pro_seat', 'buyer_pro_seat'])
  })

  it("doesn't advertise seats that aren't on sale", async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/me/team', () => HttpResponse.json({ team: { ...base, role: 'owner', seats: 1, used: 1 } })),
      http.get('*/api/v1/billing/products', () =>
        HttpResponse.json({ products: [{ ...seatAddOn, synced: false }] }),
      ),
    )
    renderApp('/account/team')
    expect(await screen.findByText('Every seat is taken. Remove someone to free a seat.')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Add seats' })).not.toBeInTheDocument()
    expect(screen.queryByText(/Extra seat/)).not.toBeInTheDocument()
  })

  it('shows a member only who manages the team', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/me/team', () =>
        HttpResponse.json({ team: { ...base, role: 'member', proActive: false, seats: 0, used: 0, ownerName: 'Alex Rivera', active: true, joinedAt: '2026-11-20T00:00:00Z' } }),
      ),
    )
    renderApp('/account/team')
    expect(await screen.findByText(/Alex Rivera/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Leave team' })).toBeInTheDocument()
    expect(screen.queryByText(/seats used/)).not.toBeInTheDocument()
  })

  it('accepts an invitation link after sign-in', async () => {
    let sent = ''
    server.use(
      signedIn,
      http.post('*/api/v1/team-invites/accept', async ({ request }) => {
        sent = ((await request.json()) as { token: string }).token
        return HttpResponse.json({ team: { ...base, role: 'member', ownerName: 'Alex Rivera', active: true, joinedAt: '2026-12-01T00:00:00Z' } })
      }),
      http.get('*/api/v1/me/team', () =>
        HttpResponse.json({ team: { ...base, role: 'member', ownerName: 'Alex Rivera', active: true, joinedAt: '2026-12-01T00:00:00Z' } }),
      ),
    )
    renderApp('/team/join?token=abc123')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Accept invitation' }))
    await waitFor(() => expect(sent).toBe('abc123'))
    expect(await screen.findByRole('heading', { name: 'Team' })).toBeInTheDocument()
  })
})
