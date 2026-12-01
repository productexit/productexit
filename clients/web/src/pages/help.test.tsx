import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderApp } from '../test/render'

describe('help', () => {
  it('renders a heading and the support mailto link', () => {
    renderApp('/help')
    expect(screen.getByRole('heading', { level: 1, name: 'Help' })).toBeInTheDocument()
    const mail = screen.getByRole('link', { name: 'support@productexit.com' })
    expect(mail).toHaveAttribute('href', 'mailto:support@productexit.com')
  })
})
