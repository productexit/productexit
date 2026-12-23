import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'
import { CounterDialog } from './counter-dialog'

it('counters with the amount shown, cents included', async () => {
  const mutate = vi.fn()
  render(<CounterDialog title="Counter" currency="USD" currentCents={6_946_619} counter={{ mutate, isPending: false, error: null }} onClose={() => {}} />)
  await userEvent.setup().click(screen.getByRole('button', { name: 'Send counter-offer' }))
  expect(mutate).toHaveBeenCalledWith(expect.objectContaining({ amountCents: 6_946_619 }), expect.anything())
})
