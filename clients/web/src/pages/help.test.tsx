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

  it('explains disputes and deal stages', () => {
    renderApp('/help')
    expect(screen.getByText('How do I open a dispute?')).toBeInTheDocument()
    expect(screen.getByText('What do the deal stages mean?')).toBeInTheDocument()
    expect(screen.getAllByRole('link', { name: 'Terms' })[0]).toHaveAttribute('href', '/legal/terms')
  })
})
