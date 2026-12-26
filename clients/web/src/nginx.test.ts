import { describe, expect, it } from 'vitest'

const files = import.meta.glob<string>(['../nginx.conf', '../security-headers.conf', './app.tsx'], {
  query: '?raw',
  import: 'default',
  eager: true,
})
// Its folder starts with a dot, which a glob skips unless told otherwise.
const wellKnown = import.meta.glob<string>('../public/.well-known/*', {
  query: '?raw',
  import: 'default',
  eager: true,
  exhaustive: true,
})
const association = wellKnown['../public/.well-known/apple-app-site-association']!
const assetLinks = wellKnown['../public/.well-known/assetlinks.json']!
const nginx = files['../nginx.conf']!
const securityHeaders = files['../security-headers.conf']!
const app = files['./app.tsx']!

const locations = [...nginx.matchAll(/^\s*location\s+(.+?)\s*\{\s*$/gm)].map((m) => m[1]!)

/** The location nginx picks: exact, then the first matching regex, then the longest prefix. */
function locationFor(path: string): string | undefined {
  if (locations.includes(`= ${path}`)) return `= ${path}`
  const regex = locations.find(
    (l) => l.startsWith('~ ') && new RegExp(l.slice(2).replace(/^"(.*)"$/, '$1')).test(path),
  )
  if (regex) return regex
  return locations
    .filter((l) => l.startsWith('/') && path.startsWith(l))
    .sort((a, b) => b.length - a.length)[0]
}

/** The directives of one location. */
function block(location: string): string {
  const start = nginx.indexOf(`location ${location} {`)
  return nginx.slice(start, nginx.indexOf('\n    }', start))
}

describe('nginx.conf', () => {
  it('uses only the kinds of location this test understands', () => {
    expect(locations.length).toBeGreaterThan(10)
    expect(locations.filter((l) => !/^(= \/|~ |\/|@)/.test(l))).toEqual([])
  })

  // A page that falls through to "location /" still opens, but with a 404
  // status, so search engines drop it.
  it('has no app page that would answer 404', () => {
    // /admin's children are nested deeper and relative; all of /admin/ is the app's.
    const paths = [...app.matchAll(/^ {10,12}<Route path="([^"*]+)"/gm)].map((m) => `/${m[1]!.replace(/:\w+/g, 'abc')}`)
    expect(paths.length).toBeGreaterThan(50)
    expect(paths).toContain('/admin')
    expect(paths).toContain('/studio/settings')
    expect(paths.filter((path) => locationFor(path) === '/')).toEqual([])
  })

  it.each(['/no-such-page', '/login/extra', '/studious', '/soldier', '/listings/abc/extra', '/r/short', '/metrics'])(
    'answers 404 for %s',
    (path) => {
      expect(locationFor(path)).toBe('/')
    },
  )

  it.each(['/', '/listings', '/listings/saas-business-1a2b3c4d', '/u/abc', '/c/saas', '/legal/terms', '/sold', '/guides/how-to-sell', '/pricing', '/about', '/software-businesses-for-sale', '/software-businesses-for-sale/under-5000'])(
    'has the API render %s',
    (path) => {
      expect(block(locationFor(path)!)).toContain('/api/v1/seo/render')
    },
  )

  it.each(['/login', '/signup', '/forgot-password', '/dashboard', '/team/join'])('keeps %s out of search engines', (path) => {
    expect(block(locationFor(path)!)).toContain('X-Robots-Tag "noindex"')
  })

  it.each(['/reset-password', '/verify-email', '/newsletter/confirm'])('sends no referrer from %s', (path) => {
    expect(block(locationFor(path)!)).toContain('Referrer-Policy no-referrer')
  })

  it('does not proxy the metrics endpoint', () => {
    expect(nginx).not.toContain('metrics')
  })

  it('accepts 52 MB uploads on the API', () => {
    const limits = [...nginx.matchAll(/client_max_body_size\s+(\S+);/g)].map((m) => m[1])
    expect(limits).toEqual(['52m', '52m'])
  })
})

describe('the iPhone app\'s links', () => {
  const path = '/.well-known/apple-app-site-association'

  it('serves the association file as JSON, from the file, with no redirect', () => {
    expect(locationFor(path)).toBe(`= ${path}`)
    const directives = block(`= ${path}`)
    expect(directives).toContain('default_type application/json;')
    expect(directives).toContain('try_files $uri =404;')
    expect(directives).toContain('include /etc/nginx/snippets/security-headers.conf;')
    expect(directives).not.toMatch(/return|rewrite|error_page|proxy_pass/)
  })

  it('gives the app confirmation links that have a token, listings, profiles and conversations, and nothing else', () => {
    expect(JSON.parse(association)).toEqual({
      applinks: {
        details: [
          {
            appIDs: ['5HUWV9W4G7.com.productexit.app'],
            components: [
              { '/': '/verify-email', '?': { token: '?*' } },
              { '/': '/listings/*' },
              { '/': '/u/*' },
              { '/': '/messages/*' },
            ],
          },
        ],
      },
    })
  })

  it.each(['/listings/invoicely-a1b2c3d4', '/u/u2', '/messages/c1'])('still serves %s to a browser without the app', (path) => {
    expect(locationFor(path)).toBeDefined()
  })
})

describe('content security policy', () => {
  it('lets the app send error reports to Sentry', () => {
    const connect = /; connect-src ([^;]+);/.exec(securityHeaders)![1]!
    expect(connect.split(' ')).toContain('https://*.ingest.us.sentry.io')
  })
})

describe('the Android app\'s links', () => {
  const path = '/.well-known/assetlinks.json'

  it('serves the asset links file as JSON, from the file, with no redirect', () => {
    expect(locationFor(path)).toBe(`= ${path}`)
    const directives = block(`= ${path}`)
    expect(directives).toContain('default_type application/json;')
    expect(directives).toContain('try_files $uri =404;')
    expect(directives).toContain('include /etc/nginx/snippets/security-headers.conf;')
    expect(directives).not.toMatch(/return|rewrite|error_page|proxy_pass/)
  })

  // Google Play signs the app people install, so these are Google's certificates, not the upload key's. It has three
  // (first, current and post-quantum), and which one a phone sees depends on its Android version. The snippet on
  // Play Console's App signing page lists only the first.
  it('trusts every key Google Play signs the app with, and no other', () => {
    expect(JSON.parse(assetLinks)).toEqual([
      {
        relation: ['delegate_permission/common.handle_all_urls'],
        target: {
          namespace: 'android_app',
          package_name: 'com.productexit.app',
          sha256_cert_fingerprints: [
            '11:62:B1:57:C2:BC:22:4E:54:98:6C:28:DD:EE:7A:C4:B8:AE:49:C8:67:1D:FD:92:F8:7E:AB:52:43:64:6F:09',
            '7E:14:D7:9D:B7:8E:5A:67:03:AA:2F:A6:60:8F:3A:62:E6:35:F8:A4:1B:27:44:61:C5:B2:EA:AF:7A:BE:D5:67',
            'EB:92:EF:D9:0B:C4:F2:5A:49:BF:A7:A9:73:84:64:B0:ED:50:8F:0F:AD:81:A0:AA:2D:EC:3D:4A:D8:9A:C1:B1',
          ],
        },
      },
    ])
  })
})

describe('secrets in addresses', () => {
  it('logs neither the query of a request nor of its referring page', () => {
    const format = /log_format no_query ([^;]+);/.exec(nginx)![1]!
    expect(format).not.toMatch(/\$(request|request_uri|args|query_string|http_referer)\b/)
    expect([...nginx.matchAll(/^\s*access_log ([^;]+);/gm)].map((m) => m[1])).toEqual(['/var/log/nginx/access.log no_query', 'off'])
  })

  it('enforces the content security policy without inline scripts', () => {
    expect(securityHeaders).toMatch(/^add_header Content-Security-Policy "/m)
    const scripts = /; script-src ([^;]+);/.exec(securityHeaders)![1]!
    expect(scripts).not.toMatch(/unsafe|\*|data:|blob:/)
  })
})
