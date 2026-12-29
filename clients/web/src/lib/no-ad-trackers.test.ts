import { describe, expect, it } from 'vitest'

// Epic 32.C5: boosts run on Meta, but the site loads no Meta ad tracker. The
// Meta Pixel, the Conversions API and stored fbclid values are non-essential
// trackers: adding one needs a real consent banner, a new Cookie Policy
// version and CSP changes first (AGENTS.md). Optimising boosts for link
// clicks needs none of them.
//
// Google Tag Manager is the site's own analytics. It belongs in the page
// shell, its bootstrap file and the content security policy, not in the app.
const sources = import.meta.glob<string>(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}', '!../lib/generated/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
})
const shell = import.meta.glob<string>(
  ['../../index.html', '../../security-headers.conf', '../../nginx.conf', '../../public/google-tag.js'],
  {
    query: '?raw',
    import: 'default',
    eager: true,
  },
)

const metaTrackers = [/connect\.facebook\.net/i, /facebook\.com\/tr\b/i, /\bfbq\s*\(/, /\bfbclid\b/i, /\b_fbp\b/, /\b_fbc\b/]
const googleTag = [/googletagmanager\.com/i, /\bgtag\s*\(/]
const googleTagFiles = new Set(['../../index.html', '../../security-headers.conf', '../../public/google-tag.js'])

describe('no ad trackers', () => {
  it('reads the app sources and the page shell', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(50)
    expect(Object.keys(shell)).toHaveLength(4)
  })

  it('loads Google Tag Manager from the page shell', () => {
    expect(shell['../../index.html']).toContain('https://www.googletagmanager.com/gtm.js?id=GTM-KL2BS35J')
    expect(shell['../../index.html']).toContain('src="/google-tag.js"')
    expect(shell['../../public/google-tag.js']).toMatch(/\bgtag\s*\(/)
    expect(shell['../../security-headers.conf']).toContain('https://*.googletagmanager.com')
  })

  it('loads no Meta Pixel, Conversions API, fbclid or other ad tracker', () => {
    const found: string[] = []
    for (const [file, text] of Object.entries({ ...sources, ...shell })) {
      for (const re of metaTrackers) {
        if (re.test(text)) found.push(`${file}: ${re}`)
      }
      if (!googleTagFiles.has(file)) {
        for (const re of googleTag) {
          if (re.test(text)) found.push(`${file}: ${re}`)
        }
      }
    }
    expect(found).toEqual([])
  })
})
