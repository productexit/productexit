import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { SOCIAL_ACCOUNTS } from '../lib/social-accounts'
import { SocialAccounts } from './social-accounts'

describe('SocialAccounts', () => {
  it('links each of our accounts by name in a new tab', () => {
    render(<SocialAccounts />)
    expect(screen.getAllByRole('link')).toHaveLength(SOCIAL_ACCOUNTS.length)
    for (const { label, url } of SOCIAL_ACCOUNTS) {
      const link = screen.getByRole('link', { name: `Product Exit on ${label} (opens in a new tab)` })
      expect(link).toHaveAttribute('href', url)
      expect(link).toHaveAttribute('target', '_blank')
      expect(link).toHaveAttribute('rel', expect.stringContaining('noopener'))
    }
  })
})
