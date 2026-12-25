import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderApp } from '../test/render'

describe('about', () => {
  it('says who runs the site and what a sale costs today', async () => {
    renderApp('/about')
    expect(await screen.findByRole('heading', { level: 1, name: 'About Product Exit' })).toBeInTheDocument()
    expect(screen.getByText(/It is run by Lextures LLC/)).toBeInTheDocument()
    expect(await screen.findByText(/normally 5% of the sale price\. The Escrow\.com fee is paid by the buyer\./)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'About' })).toHaveAttribute('href', '/about')
  })
})
