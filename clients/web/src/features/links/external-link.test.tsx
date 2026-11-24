import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ExternalLink } from './external-link'

/** Advance one second per act() so React re-arms the countdown timer between ticks. */
async function wait(seconds: number) {
  for (let i = 0; i < seconds; i++) await act(() => vi.advanceTimersByTimeAsync(1000))
}

describe('ExternalLink', () => {
  const open = vi.fn<(...args: unknown[]) => Window | null>()
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    open.mockReset().mockReturnValue({} as Window)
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
    expect(open).toHaveBeenCalledWith('https://github.com/acme', '_blank', 'noopener,noreferrer')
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

  it('offers a manual button when the browser blocks the tab', async () => {
    open.mockReturnValue(null)
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    render(<ExternalLink url="https://github.com/acme">GitHub</ExternalLink>)
    await user.click(screen.getByRole('link', { name: 'GitHub' }))
    await wait(3)
    expect(screen.getByRole('status')).toHaveTextContent(/blocked/i)
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })
})
