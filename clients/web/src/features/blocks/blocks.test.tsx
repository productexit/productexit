import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { listingId, noTrack } from '../../test/mocks/fixtures'
import { signedIn, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { BlockButton } from './block-button'

const convId = '70000000-0000-4000-8000-000000000001'
const priyaId = '00000000-0000-4000-8000-00000000d3e0'

/** A server that remembers whether Priya is blocked, and the calls made. */
function blockServer(blocked: boolean) {
  const state = { blocked, calls: [] as string[] }
  const change = (next: boolean) => ({ request, params }: { request: Request; params: Record<string, unknown> }) => {
    state.calls.push(`${request.method} ${String(params.id)}`)
    state.blocked = next
    return new HttpResponse(null, { status: 204 })
  }
  server.use(
    http.get('*/api/v1/me/blocks', () =>
      HttpResponse.json({
        blocks: state.blocked ? [{ userId: priyaId, displayName: 'Priya N.', avatarUrl: '', createdAt: '2026-12-01T10:00:00Z' }] : [],
      }),
    ),
    http.put('*/api/v1/me/blocks/:id', change(true)),
    http.delete('*/api/v1/me/blocks/:id', change(false)),
    http.get('*/api/v1/conversations/:id', () =>
      HttpResponse.json({
        conversation: {
          id: convId,
          listingId,
          listingName: 'ShipLog',
          role: 'buyer',
          other: { id: priyaId, displayName: 'Priya N.', avatarUrl: '' },
          lastMessage: 'Hello',
          lastMessageAt: '2026-11-23T10:00:00Z',
          unreadCount: 0,
          buyer: null,
          blockedByMe: state.blocked,
          messages: [
            {
              id: '71000000-0000-4000-8000-000000000001', senderId: priyaId, body: 'Hello', createdAt: '2026-11-23T10:00:00Z',
              likeCount: 0, likedByMe: false, reportedByMe: false, removed: false, attachments: [],
            },
          ],
        },
      }),
    ),
    http.get('*/api/v1/profiles/:id', ({ params }) =>
      HttpResponse.json({
        profile: {
          id: params.id, displayName: 'Priya N.', firstName: '', lastName: '', headline: '', about: '', expertise: [], avatarUrl: '',
          backgroundClear: false, identityVerified: false, memberSince: '2026-01-01T00:00:00Z', buyer: null, reviews: [],
          track: noTrack,
        },
      }),
    ),
  )
  return state
}

describe('in a conversation', () => {
  it('blocks after saying what it does, keeps the thread readable, and unblocks', async () => {
    server.use(signedIn)
    const state = blockServer(false)
    renderApp(`/messages/${convId}`)
    const user = userEvent.setup()
    const button = await screen.findByRole('button', { name: 'Block Priya N.' })

    await user.click(button)
    const dialog = screen.getByRole('dialog', { name: 'Block Priya N.?' })
    expect(dialog).toHaveTextContent('Open and completed deals between you go on')
    expect(dialog).toHaveTextContent("Blocking isn't a report")
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    expect(state.calls).toEqual([])
    expect(button).toHaveFocus()

    await user.click(button)
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Block' }))
    const unblock = await screen.findByRole('button', { name: 'Unblock Priya N.' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(unblock).toHaveFocus()
    expect(screen.getByRole('article', { name: 'Message from Priya N.' })).toBeInTheDocument()
    expect(screen.queryByRole('textbox', { name: 'Reply' })).not.toBeInTheDocument()
    expect(screen.getByText(/You blocked Priya N\./)).toBeInTheDocument()

    await user.click(unblock)
    await user.click(within(screen.getByRole('dialog', { name: 'Unblock Priya N.?' })).getByRole('button', { name: 'Unblock' }))
    expect(await screen.findByRole('textbox', { name: 'Reply' })).toBeInTheDocument()
    expect(state.calls).toEqual([`PUT ${priyaId}`, `DELETE ${priyaId}`])
  })

  it('shows why a block failed and leaves the dialog open', async () => {
    server.use(signedIn)
    blockServer(false)
    server.use(
      http.put('*/api/v1/me/blocks/:id', () =>
        HttpResponse.json({ error: { code: 'NOT_FOUND', message: "We couldn't find this person." } }, { status: 404 }),
      ),
    )
    renderApp(`/messages/${convId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Block Priya N.' }))
    const dialog = screen.getByRole('dialog')
    await user.click(within(dialog).getByRole('button', { name: 'Block' }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent("We couldn't find this person.")
  })
})

describe('while a block is being saved', () => {
  it('keeps asking to block when the page already shows the person as blocked', async () => {
    let release = () => {}
    const held = new Promise<void>((resolve) => { release = resolve })
    const calls: string[] = []
    server.use(
      http.all('*/api/v1/me/blocks/:id', async ({ request }) => {
        calls.push(request.method)
        await held
        return new HttpResponse(null, { status: 204 })
      }),
    )
    const queryClient = new QueryClient()
    const ui = (blocked: boolean) => (
      <QueryClientProvider client={queryClient}>
        <BlockButton person={{ id: priyaId, name: 'Priya N.' }} blocked={blocked} />
      </QueryClientProvider>
    )
    const { rerender } = render(ui(false))
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Block Priya N.' }))
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Block' }))
    await waitFor(() => expect(calls).toEqual(['PUT']))

    rerender(ui(true)) // a refresh of the page got there first
    expect(screen.getByRole('dialog', { name: 'Block Priya N.?' })).toHaveTextContent('Open and completed deals between you go on')
    release()
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(calls).toEqual(['PUT'])

    // Opened again, it offers the opposite.
    await user.click(screen.getByRole('button', { name: 'Unblock Priya N.' }))
    expect(screen.getByRole('dialog', { name: 'Unblock Priya N.?' })).toBeInTheDocument()
  })
})

describe('on a public profile', () => {
  it('says so when the block list fails to load, and retries', async () => {
    server.use(signedIn)
    blockServer(true)
    const working = http.get('*/api/v1/me/blocks', () =>
      HttpResponse.json({ blocks: [{ userId: priyaId, displayName: 'Priya N.', avatarUrl: '', createdAt: '2026-12-01T10:00:00Z' }] }))
    server.use(http.get('*/api/v1/me/blocks', () => HttpResponse.json({ error: { code: 'INTERNAL', message: 'Nope.' } }, { status: 500 })))
    renderApp(`/u/${priyaId}`)
    const user = userEvent.setup()
    expect(await screen.findByRole('alert')).toHaveTextContent("We couldn't check whether you blocked this person.")
    expect(screen.queryByRole('button', { name: /Block/ })).not.toBeInTheDocument()

    server.use(working)
    await user.click(screen.getByRole('button', { name: 'Try again' }))
    const unblock = await screen.findByRole('button', { name: 'Unblock Priya N.' })
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    await waitFor(() => expect(unblock).toHaveFocus())
  })

  it('blocks and unblocks someone else', async () => {
    server.use(signedIn)
    const state = blockServer(false)
    renderApp(`/u/${priyaId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Block Priya N.' }))
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Block' }))
    expect(await screen.findByRole('button', { name: 'Unblock Priya N.' })).toBeInTheDocument()
    expect(state.calls).toEqual([`PUT ${priyaId}`])
  })

  it('is not offered on your own profile or to visitors', async () => {
    blockServer(false)
    const visitor = renderApp(`/u/${priyaId}`)
    await screen.findByRole('heading', { level: 1, name: 'Priya N.' })
    expect(screen.queryByRole('button', { name: /Block/ })).not.toBeInTheDocument()
    visitor.unmount()

    server.use(signedIn)
    renderApp(`/u/${testUser.id}`)
    await screen.findByRole('link', { name: 'Edit profile' })
    expect(screen.queryByRole('button', { name: /Block/ })).not.toBeInTheDocument()
  })
})

describe('under Security', () => {
  it('lists blocked people, and moves focus to the result after unblocking', async () => {
    server.use(
      signedIn,
      // The list doesn't depend on two-factor loading.
      http.get('*/api/v1/me/mfa', () => HttpResponse.json({ error: { code: 'INTERNAL', message: 'Nope.' } }, { status: 500 })),
    )
    const state = blockServer(true)
    renderApp('/account/security')
    const user = userEvent.setup()
    const list = await screen.findByRole('list', { name: 'Blocked people' })
    expect(within(list).getByRole('link', { name: 'Priya N.' })).toHaveAttribute('href', `/u/${priyaId}`)

    await user.click(within(list).getByRole('button', { name: 'Unblock Priya N.' }))
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Unblock' }))
    await waitFor(() => expect(screen.getByText('Priya N. is unblocked.')).toHaveFocus())
    expect(screen.getByText("You haven't blocked anyone.")).toBeInTheDocument()
    expect(state.calls).toEqual([`DELETE ${priyaId}`])
  })
})
