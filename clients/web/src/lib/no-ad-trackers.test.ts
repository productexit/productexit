import { describe, expect, it } from 'vitest'

// Epic 32.C5: boosts run on Meta, but the site loads no Meta ad tracker. The
// Meta Pixel, the Conversions API and stored fbclid values are non-essential
// trackers: adding one needs a real consent banner, a new Cookie Policy
// version and CSP changes first (AGENTS.md). Optimising boosts for link
// clicks needs none of them.
//
// Tag managers are banned too, everywhere: whoever controls the tag account can
// run code on every page, including /login and /admin, with no deploy or review.
// The site's own analytics is cookieless Plausible, on public pages only.
const sources = import.meta.glob<string>(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}', '!../lib/generated/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
})
const shell = import.meta.glob<string>(
  ['../../index.html', '../../security-headers.conf', '../../nginx.conf', '../../public/*.js'],
  {
    query: '?raw',
    import: 'default',
    eager: true,
  },
)

const metaTrackers = [/connect\.facebook\.net/i, /facebook\.com\/tr\b/i, /\bfbq\s*\(/, /\bfbclid\b/i, /\b_fbp\b/, /\b_fbc\b/]
const tagManagers = [/googletagmanager\.com/i, /google-analytics\.com/i, /\bgtag\s*\(/, /\bdataLayer\b/]

describe('no ad trackers', () => {
  it('reads the app sources and the page shell', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(50)
    expect(Object.keys(shell)).toHaveLength(3)
  })

  it('loads no Meta Pixel, Conversions API, fbclid, other ad tracker or tag manager', () => {
    const found: string[] = []
    for (const [file, text] of Object.entries({ ...sources, ...shell })) {
      for (const re of [...metaTrackers, ...tagManagers]) {
        if (re.test(text)) found.push(`${file}: ${re}`)
      }
    }
    expect(found).toEqual([])
  })
})
