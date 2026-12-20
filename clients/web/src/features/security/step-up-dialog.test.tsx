import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { StepUpHost } from './step-up-dialog'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const refused = (status: number, code: string, message: string) =>
  new Response(JSON.stringify({ error: { code, message } }), { status, headers: { 'Content-Type': 'application/json' } })

it('stays open and says how long to wait when codes are limited, and cancelling ends the action', async () => {
  const fetchMock = vi.fn((url: string) =>
    Promise.resolve(
      url.endsWith('/me/mfa/step-up')
        ? refused(429, 'RATE_LIMITED', 'Too many requests. Try again in 40 minutes.')
        : refused(403, 'MFA_STEP_UP_REQUIRED', 'Confirm it’s you.'),
    ),
  )
  vi.stubGlobal('fetch', fetchMock)
  render(
    <QueryClientProvider client={new QueryClient()}>
      <StepUpHost />
    </QueryClientProvider>,
  )

  const action = apiFetch('/api/v1/auth/password', z.undefined(), { method: 'POST', body: {} })
  const outcome = expect(action).rejects.toMatchObject({ code: 'MFA_STEP_UP_REQUIRED' })
  fireEvent.change(await screen.findByLabelText('Code'), { target: { value: '123456' } })
  fireEvent.click(screen.getByRole('button', { name: 'Confirm' }))

  expect(await screen.findByText(/Try again in 40 minutes/)).toBeTruthy()
  expect(screen.getByRole('dialog')).toBeTruthy()

  fireEvent.keyDown(document, { key: 'Escape' })
  await outcome
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  // The action was never sent again, and the code was tried once.
  expect(fetchMock).toHaveBeenCalledTimes(2)
})
