import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'
import { CounterDialog } from './counter-dialog'

it('counters with the amount shown, cents included', async () => {
  const mutate = vi.fn()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <CounterDialog title="Counter" currency="USD" currentCents={6_946_619} counter={{ mutate, isPending: false, error: null }} onClose={() => {}} />
    </QueryClientProvider>,
  )
  await userEvent.setup().click(screen.getByRole('button', { name: 'Send counter-offer' }))
  expect(mutate).toHaveBeenCalledWith(expect.objectContaining({ amountCents: 6_946_619 }), expect.anything())
})
