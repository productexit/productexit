import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { AppDownload } from './app-download'

describe('AppDownload', () => {
  it.each([
    ['Download on the App Store', 'https://apps.apple.com/app/id6850508304', '/badges/app-store.svg'],
    ['Get it on Google Play', 'https://play.google.com/store/apps/details?id=com.productexit.app', '/badges/google-play.svg'],
  ])('links the official badge: %s', (label, url, src) => {
    render(<AppDownload />)
    const link = screen.getByRole('link', { name: label })
    expect(link).toHaveAttribute('href', url)
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    expect(screen.getByRole('img', { name: label })).toHaveAttribute('src', src)
  })

  it('puts the App Store badge first, as Apple asks', () => {
    render(<AppDownload />)
    expect(screen.getAllByRole('link')[0]).toHaveAccessibleName('Download on the App Store')
  })
})
