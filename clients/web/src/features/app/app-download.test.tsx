import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { AppDownload } from './app-download'

describe('AppDownload', () => {
  it.each([
    ['App Store', 'https://apps.apple.com/app/id6850508304'],
    ['Google Play', 'https://play.google.com/store/apps/details?id=com.productexit.app'],
  ])('links to the app on %s', (store, url) => {
    render(<AppDownload />)
    const link = screen.getByRole('link', { name: new RegExp(store) })
    expect(link).toHaveAttribute('href', url)
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  })
})
