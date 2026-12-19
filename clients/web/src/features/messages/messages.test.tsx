import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { listingDetail, listingId } from '../../test/mocks/fixtures'
import { signedIn, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { messageForm } from './api'

const convId = '70000000-0000-4000-8000-000000000001'
const sellerId = '00000000-0000-4000-8000-00000000d3e0'
const msgId = (n: number) => `71000000-0000-4000-8000-00000000000${n}`

const summary = {
  id: convId,
  listingId,
  listingName: 'ShipLog',
  role: 'buyer' as const,
  other: { id: sellerId, displayName: 'Priya N.', avatarUrl: '' },
  lastMessage: 'Yes, **verified**.',
  lastMessageAt: '2026-11-23T10:00:00Z',
  unreadCount: 1,
}

function message(n: number, senderId: string, body: string, extra: Record<string, unknown> = {}) {
  return {
    id: msgId(n),
    senderId,
    body,
    createdAt: '2026-11-23T10:00:00Z',
    likeCount: 0,
    likedByMe: false,
    reportedByMe: false,
    removed: false,
    attachments: [],
    ...extra,
  }
}

function thread(messages: ReturnType<typeof message>[]) {
  return http.get('*/api/v1/conversations/:id', () => HttpResponse.json({ conversation: { ...summary, buyer: null, blockedByMe: false, messages } }))
}

describe('asking a seller', () => {
  it('sends anonymous visitors to log in first', async () => {
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Message the seller' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
  })

  it('is not offered on your own listing', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/listings/:id', () =>
        HttpResponse.json({ listing: listingDetail({ isSeller: true, productId: null, dealId: null, pendingOffer: null }) }),
      ),
    )
    renderApp(`/listings/${listingId}`)
    await screen.findByRole('heading', { level: 1, name: 'ShipLog' })
    expect(screen.queryByRole('button', { name: 'Message the seller' })).not.toBeInTheDocument()
  })

  it('sends the typed message as multipart and opens the conversation', async () => {
    const sent: string[] = []
    server.use(
      signedIn,
      http.post('*/api/v1/listings/:id/conversations', async ({ request }) => {
        sent.push(await request.text())
        return HttpResponse.json({ conversationId: convId, messageId: msgId(1) }, { status: 201 })
      }),
      http.get('*/api/v1/me/conversations', () => HttpResponse.json({ conversations: [summary] })),
      thread([message(1, testUser.id, 'Is the MRR verified? https://example.com/stripe')]),
    )
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Message the seller' }))
    const dialog = await screen.findByRole('dialog', { name: 'Ask about ShipLog' })
    const send = within(dialog).getByRole('button', { name: 'Send message' })
    expect(send).toBeDisabled() // nothing to send yet

    await user.click(within(dialog).getByRole('textbox', { name: 'Your question' }))
    await user.keyboard('Is the MRR verified? https://example.com/stripe')
    const file = new File(['%PDF-1.4'], 'p&l.pdf', { type: 'application/pdf' })
    await user.upload(within(dialog).getByLabelText('Attach files'), file)
    expect(within(dialog).getByText('p&l.pdf')).toBeInTheDocument() // preview chip before sending
    // (jsdom's File can't be streamed by Node's fetch, so send without it; messageForm is tested below.)
    await user.click(within(dialog).getByRole('button', { name: 'Remove p&l.pdf' }))
    expect(within(dialog).queryByText('p&l.pdf')).not.toBeInTheDocument()

    await user.click(send)
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toMatch(/name="body"\r\n\r\nIs the MRR verified\? https:\/\/example\.com\/stripe\r\n/)
    // Lands in the thread.
    expect(await screen.findByRole('heading', { level: 1, name: 'Messages' })).toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('link', { name: 'https://example.com/stripe' })).toBeInTheDocument())
  })

  it('rejects an oversized file before uploading', async () => {
    server.use(signedIn)
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup({ applyAccept: false })
    await user.click(await screen.findByRole('button', { name: 'Message the seller' }))
    const dialog = await screen.findByRole('dialog')
    const big = new File([new Uint8Array(10 * 1024 * 1024 + 1)], 'big.zip')
    await user.upload(within(dialog).getByLabelText('Attach files'), big)
    expect(await within(dialog).findByRole('alert')).toHaveTextContent('larger than 10 MB')
    expect(within(dialog).queryByText('big.zip')).not.toBeInTheDocument()
  })
})

describe('inbox and thread', () => {
  it('lists conversations with an unread badge', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/me/conversations', () => HttpResponse.json({ conversations: [summary] })),
      http.get('*/api/v1/me/conversations/unread', () => HttpResponse.json({ count: 3 })),
    )
    renderApp('/messages')
    const row = await screen.findByRole('link', { name: /Priya N\./ })
    expect(row).toHaveTextContent('ShipLog')
    expect(row).toHaveTextContent('Yes, verified.') // markdown stripped in the preview
    // The nav shows a notification.
    expect(await screen.findByText('3', { selector: 'span' })).toBeInTheDocument()
  })

  it('renders markdown safely and marks the thread read', async () => {
    const marked: string[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/me/conversations', () => HttpResponse.json({ conversations: [summary] })),
      thread([
        message(
          1,
          sellerId,
          'Yes, **verified** via [Stripe](https://stripe.com) and https://auto.example.org\n\n<script>window.pwned=1</script>\n\n![tracker](https://evil.example/p.png)\n\n[bad](javascript:alert(1))',
        ),
      ]),
      http.post('*/api/v1/conversations/:id/read', ({ params }) => {
        marked.push(String(params.id))
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp(`/messages/${convId}`)
    const article = await screen.findByRole('article', { name: 'Message from Priya N.' })

    expect(within(article).getByText('verified').tagName).toBe('STRONG')
    const stripe = within(article).getByRole('link', { name: 'Stripe' })
    expect(stripe).toHaveAttribute('href', 'https://stripe.com')
    expect(stripe).toHaveAttribute('target', '_blank')
    expect(stripe.getAttribute('rel')).toContain('noopener')
    expect(within(article).getByRole('link', { name: 'https://auto.example.org' })).toHaveAttribute('href', 'https://auto.example.org')
    // Nothing executable or remote.
    expect(article.querySelector('script, img')).toBeNull()
    expect(within(article).queryByRole('link', { name: 'bad' })?.getAttribute('href') ?? '').not.toContain('javascript')
    await waitFor(() => expect(marked).toEqual([convId]))
  })

  it('likes and reports the other person’s message, but not your own', async () => {
    const calls: string[] = []
    const reports: unknown[] = []
    server.use(
      signedIn,
      thread([message(1, sellerId, 'Happy to help.'), message(2, testUser.id, 'Thanks!', { likeCount: 2 })]),
      http.put('*/api/v1/messages/:id/like', ({ params }) => {
        calls.push(`like ${String(params.id)}`)
        return new HttpResponse(null, { status: 204 })
      }),
      http.post('*/api/v1/messages/:id/report', async ({ request, params }) => {
        reports.push({ id: params.id, ...((await request.json()) as object) })
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp(`/messages/${convId}`)
    const theirs = await screen.findByRole('article', { name: 'Message from Priya N.' })
    const mine = screen.getByRole('article', { name: 'Message from you' })
    expect(within(mine).queryByRole('button', { name: /like/i })).not.toBeInTheDocument()
    expect(within(mine).queryByRole('button', { name: /report/i })).not.toBeInTheDocument()
    expect(mine).toHaveTextContent('2')

    const user = userEvent.setup()
    await user.click(within(theirs).getByRole('button', { name: 'Like message' }))
    await waitFor(() => expect(calls).toEqual([`like ${msgId(1)}`]))

    await user.click(within(theirs).getByRole('button', { name: /Report/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Report this message' })
    await user.selectOptions(within(dialog).getByLabelText('Reason'), 'scam')
    await user.type(within(dialog).getByLabelText('Details (optional)'), 'Asked me to pay off-platform')
    await user.click(within(dialog).getByRole('button', { name: 'Report message' }))
    await waitFor(() => expect(reports).toEqual([{ id: msgId(1), reason: 'scam', details: 'Asked me to pay off-platform' }]))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('shows a not-found message for someone else’s conversation', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/conversations/:id', () =>
        HttpResponse.json({ error: { code: 'NOT_FOUND', message: 'Conversation not found.' } }, { status: 404 }),
      ),
    )
    renderApp(`/messages/${convId}`)
    expect(await screen.findByText(/doesn't exist, or it isn't yours/)).toBeInTheDocument()
  })

  it('replies from the editor', async () => {
    const sent: string[] = []
    server.use(
      signedIn,
      thread([message(1, sellerId, 'Hello')]),
      http.post('*/api/v1/conversations/:id/messages', async ({ request }) => {
        sent.push(await request.text())
        return HttpResponse.json({ conversationId: convId, messageId: msgId(2) }, { status: 201 })
      }),
    )
    renderApp(`/messages/${convId}`)
    const user = userEvent.setup()
    await screen.findByRole('article', { name: 'Message from Priya N.' })
    await user.click(screen.getByRole('textbox', { name: 'Reply' }))
    await user.keyboard('Thanks, one more thing')
    await user.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toMatch(/name="body"\r\n\r\nThanks, one more thing\r\n/)
    // The editor is cleared for the next message.
    await waitFor(() => expect(screen.getByRole('textbox', { name: 'Reply' })).toBeEmptyDOMElement())
  })
})

describe('messageForm', () => {
  it('carries the markdown and every file', () => {
    const a = new File(['a'], 'a.png', { type: 'image/png' })
    const b = new File(['b'], 'b.pdf', { type: 'application/pdf' })
    const form = messageForm('**hi**', [a, b])
    expect(form.get('body')).toBe('**hi**')
    expect(form.getAll('files').map((f) => (f as File).name)).toEqual(['a.png', 'b.pdf'])
  })
})
