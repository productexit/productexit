import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { FeeSummary } from './fee-summary'

function show(props: Partial<Parameters<typeof FeeSummary>[0]> = {}) {
  return render(
    <MemoryRouter>
      <FeeSummary priceCents={1_000_000} currency="USD" feeBps={500} {...props} />
    </MemoryRouter>,
  )
}

describe('FeeSummary', () => {
  it('shows the rate and the amount', () => {
    show()
    expect(screen.getByText(/success fee: 5% of the price \(\$500\.00\), paid by the seller/i)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /full fee terms/i })).toHaveAttribute('href', '/legal/fees')
  })

  it('shows only the rate without a price', () => {
    show({ priceCents: null })
    expect(screen.getByText(/success fee: 5% of the price, paid by the seller/i)).toBeInTheDocument()
  })

  it.each([
    ['buyer', /paid by the buyer/],
    ['seller', /paid by the seller\./],
    ['split', /split between buyer and seller/],
  ] as const)('words the Escrow.com payer for %s', (payer, re) => {
    show({ escrowFeePayer: payer })
    expect(screen.getByText(/Escrow\.com fee:/)).toHaveTextContent(re)
  })

  it('says the success fee is waived when it is 0', () => {
    show({ feeBps: 0 })
    expect(screen.getByText('Product Exit success fee: waived.')).toBeInTheDocument()
    expect(screen.queryByText(/of the price/)).not.toBeInTheDocument()
  })

  it('renders nothing when no fee data is known', () => {
    const { container } = show({ feeBps: null })
    expect(container).toBeEmptyDOMElement()
  })
})
