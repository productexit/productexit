import { describe, expect, it } from 'vitest'

// Epic 32.C5: boosts run on Meta, but the site loads no ad tracker. The Meta
// Pixel, the Conversions API and stored fbclid values are non-essential
// trackers: adding one needs a real consent banner, a new Cookie Policy
// version and CSP changes first (AGENTS.md). Optimising boosts for link
// clicks needs none of them.
const sources = import.meta.glob<string>(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}', '!../lib/generated/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
})
const shell = import.meta.glob<string>(['../../index.html', '../../security-headers.conf', '../../nginx.conf'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

const trackers = [/connect\.facebook\.net/i, /facebook\.com\/tr\b/i, /\bfbq\s*\(/, /\bfbclid\b/i, /\b_fbp\b/, /\b_fbc\b/, /googletagmanager\.com/i, /\bgtag\s*\(/]

describe('no ad trackers', () => {
  it('reads the app sources and the page shell', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(50)
    expect(Object.keys(shell)).toHaveLength(3)
  })

  it('loads no Meta Pixel, Conversions API, fbclid or other ad tracker', () => {
    const found: string[] = []
    for (const [file, text] of Object.entries({ ...sources, ...shell })) {
      for (const re of trackers) {
        if (re.test(text)) found.push(`${file}: ${re}`)
      }
    }
    expect(found).toEqual([])
  })
})
