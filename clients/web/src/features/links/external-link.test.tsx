import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ExternalLink } from './external-link'

/** Advance one second per act() so React re-arms the countdown timer between ticks. */
async function wait(seconds: number) {
  for (let i = 0; i < seconds; i++) await act(() => vi.advanceTimersByTimeAsync(1000))
}

describe('ExternalLink', () => {
  /** The links followed inside the new tab. */
  let followed: { href: string; rel: string; opener: unknown }[]
  let tab: { opener: unknown; closed: boolean; document: Document }
  let blocked: boolean
  // As in a browser: null when the tab is blocked, and always null with noopener or noreferrer.
  const open = vi.fn((_url?: string, _target?: string, features = '') =>
    blocked || /noopener|noreferrer/.test(features) ? null : (tab as unknown as Window),
  )
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    blocked = false
    followed = []
    tab = { opener: window, closed: false, document: document.implementation.createHTMLDocument() }
    tab.document.addEventListener('click', (e) => {
      const { href, rel } = e.target as HTMLAnchorElement
      followed.push({ href, rel, opener: tab.opener })
    })
    open.mockClear()
    vi.stubGlobal('open', open)
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('warns first, then opens a new tab after 3 seconds', async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    render(<ExternalLink url="https://github.com/acme">GitHub</ExternalLink>)
    await user.click(screen.getByRole('link', { name: 'GitHub' }))

    expect(screen.getByRole('dialog', { name: /leaving product exit/i })).toBeInTheDocument()
    expect(open).not.toHaveBeenCalled()

    await wait(2)
    expect(open).not.toHaveBeenCalled()
    await wait(1)
    expect(open).toHaveBeenCalledOnce()
    // No way back to this page, and no referrer, for the seller's site.
    expect(followed).toEqual([{ href: 'https://github.com/acme', rel: 'noopener noreferrer', opener: null }])
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('does not open anything when the visitor stays', async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    render(<ExternalLink url="https://github.com/acme">GitHub</ExternalLink>)
    await user.click(screen.getByRole('link', { name: 'GitHub' }))
    await user.click(screen.getByRole('button', { name: 'Stay here' }))
    await wait(5)
    expect(open).not.toHaveBeenCalled()
  })

  it('offers a link to follow when the browser blocks the tab', async () => {
    blocked = true
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    render(<ExternalLink url="https://github.com/acme">GitHub</ExternalLink>)
    await user.click(screen.getByRole('link', { name: 'GitHub' }))
    await wait(3)
    expect(screen.getByRole('status')).toHaveTextContent(/blocked/i)
    const link = screen.getByRole('link', { name: 'Open github.com' })
    expect(link).toHaveAttribute('href', 'https://github.com/acme')
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer nofollow ugc')

    await user.click(link)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('never runs a script address', async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    render(<ExternalLink url="data:text/html,hi">Odd</ExternalLink>)
    await user.click(screen.getByRole('link', { name: 'Odd' }))
    await wait(3)
    expect(open).not.toHaveBeenCalled()
    expect(followed).toEqual([])
  })
})
