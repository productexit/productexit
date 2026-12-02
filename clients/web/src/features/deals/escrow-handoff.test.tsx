import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { EscrowHandoff } from './escrow-handoff'

describe('EscrowHandoff', () => {
  it('explains the hand-off and offers no money-moving button', () => {
    render(<EscrowHandoff status="handover_in_progress" />)
    expect(screen.getByText(/happen on escrow\.com, not in Product Exit/)).toBeInTheDocument()
    expect(screen.getByText(/up to about 5 minutes/)).toBeInTheDocument()
    expect(screen.getByText(/marks it received and accepts it on Escrow\.com/)).toBeInTheDocument()
    expect(screen.getByText(/Refunded: Escrow\.com returned the money/)).toBeInTheDocument()
    expect(screen.queryByRole('button')).toBeNull()
    expect(screen.getByText(/does not update Escrow\.com/)).toBeInTheDocument()
    const link = screen.getByRole('link', { name: /Escrow\.com/ })
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  })

  it('shows while awaiting funding and hides outside escrow stages', () => {
    const { rerender } = render(<EscrowHandoff status="awaiting_funding" />)
    expect(screen.getByText('How escrow works')).toBeInTheDocument()
    rerender(<EscrowHandoff status="completed" />)
    expect(screen.queryByText('How escrow works')).toBeNull()
    rerender(<EscrowHandoff status="loi" />)
    expect(screen.queryByText('How escrow works')).toBeNull()
  })
})
