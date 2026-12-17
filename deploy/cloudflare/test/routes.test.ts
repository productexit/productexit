import { readFileSync } from 'node:fs'

import { describe, expect, it } from 'vitest'

import { API_BODY_LIMIT, DEFAULT_BODY_LIMIT, normalizePath, route } from '../src/routes'

const nginx = readFileSync(new URL('../../../clients/web/nginx.conf', import.meta.url), 'utf8')

const app = readFileSync(new URL('../../../clients/web/src/app.tsx', import.meta.url), 'utf8')

const api = { kind: 'api', maxBodyBytes: DEFAULT_BODY_LIMIT }
const bigApi = { kind: 'api', maxBodyBytes: API_BODY_LIMIT }
const seo = (path: string) => ({ kind: 'seo', path })

describe('route', () => {
  it.each([
    ['/api/v1/listings', bigApi],
    ['/api/v1/webhooks/escrowcom/s3cret', bigApi],
    ['/api/v1/webhooks/stripe', bigApi],
    ['/api/v1/seo/render', bigApi],
    ['/public-api/v1/listings', api],
    ['/robots.txt', api],
    ['/sitemap.xml', api],
    ['/sitemaps/listings.xml', api],
    ['/r/AbCd1234', api],
    ['/', seo('/')],
    ['/listings/saas-business-1a2b3c4d', seo('/listings/saas-business-1a2b3c4d')],
    ['/listings/0b6f1c1e-1111-2222-3333-444455556666', seo('/listings/0b6f1c1e-1111-2222-3333-444455556666')],
    ['/u/abc', seo('/u/abc')],
    ['/c/saas', seo('/c/saas')],
    ['/legal/terms', seo('/legal/terms')],
    ['/legal/terms/versions/2', seo('/legal/terms/versions/2')],
    ['/sold', seo('/sold')],
    ['/sold/', seo('/sold/')],
    ['/sold/abc', seo('/sold/abc')],
    ['/guides', seo('/guides')],
    ['/guides/how-to-sell', seo('/guides/how-to-sell')],
    ['/listings/abc/', seo('/listings/abc/')],
    ['/valuation', seo('/valuation')],
    ['/valuation/', seo('/valuation/')],
    ['/pricing', seo('/pricing')],
    ['/newsletter', seo('/newsletter')],
    ['/help', seo('/help')],
    // nginx matches the decoded, merged path.
    ['/c/sa%61s', seo('/c/saas')],
    ['//listings//abc', seo('/listings/abc')],
    ['/%61pi/v1/listings', bigApi],
    ['/assets/index-abc.js', { kind: 'asset' }],
    ['/reset-password', { kind: 'token-page' }],
    ['/verify-email', { kind: 'token-page' }],
    ['/newsletter/confirm', { kind: 'token-page' }],
    ['/reset-password/', { kind: 'token-page' }],
    ['/login', { kind: 'app' }],
    ['/login/', { kind: 'app' }],
    ['/listings', { kind: 'app' }],
    ['/listings/', { kind: 'app' }],
    ['/forgot-password', { kind: 'unlisted-page' }],
    ['/dashboard/', { kind: 'unlisted-page' }],
    ['/team/join', { kind: 'unlisted-page' }],
    ['/admin', { kind: 'app' }],
    ['/studio/listings/1', { kind: 'app' }],
    ['/_edge/ready', { kind: 'ready' }],
    ['/health/ready', { kind: 'ready' }],
    ['/_edge/metrics', { kind: 'metrics' }],
  ])('%s', (path, expected) => {
    expect(route(path)).toEqual(expected)
  })

  it.each([
    '/listings/abc/extra',
    '/listings/a%20b',
    '/listings/a%3Fpath%3D%2Fx',
    '/listings/x&path=y',
    '/legal',
    '/soldier',
    '/guidesx',
    '/r/short',
    '/r/AbCd12345',
    '/r/AbCd-234',
    '/api',
    '/public-api',
    '/health',
    // The API's own path is not exposed: see /_edge/metrics.
    '/metrics',
    '/_edge/metrics/extra',
    '/assets',
    '/favicon.svg',
    '/index.html',
    '/no-such-page',
    '/login/extra',
    '/studious',
    '/valuation/extra',
  ])('%s is a file or not found', (path) => {
    expect(route(path)).toEqual({ kind: 'file' })
  })

  it('refuses bad encoding and paths above the root', () => {
    expect(route('/listings/%zz')).toEqual({ kind: 'bad-request' })
    expect(route('/%2e%2e%2fetc')).toEqual({ kind: 'bad-request' })
    expect(route('/a%00b')).toEqual({ kind: 'bad-request' })
  })

  it('resolves dot segments before choosing', () => {
    expect(normalizePath('/listings%2F..%2Fapi/x')).toBe('/api/x')
    expect(normalizePath('/a/b/..')).toBe('/a/')
    expect(normalizePath('/a/./b')).toBe('/a/b')
  })
})

describe('nginx.conf', () => {
  // A new or changed location needs the same change in src/routes.ts.
  it('has exactly the locations the Worker mirrors', () => {
    const locations = [...nginx.matchAll(/^\s*location\s+(.+?)\s*\{\s*$/gm)].map((m) => m[1])
    expect(locations).toEqual([
      '/api/v1/webhooks/escrowcom/',
      '/api/',
      '= /health/ready',
      '/public-api/',
      '= /robots.txt',
      '= /sitemap.xml',
      '/sitemaps/',
      '~ "^/r/[A-Za-z0-9]{8}$"',
      '= /',
      '~ ^/(listings|u|c)/[A-Za-z0-9._~-]+/?$',
      '~ ^/legal/[A-Za-z0-9._~/-]+$',
      '~ ^/((sold|guides)(/[A-Za-z0-9._~/-]*)?|(valuation|pricing|newsletter|help)/?)$',
      '@spa',
      '/assets/',
      '~ ^/(reset-password|verify-email|newsletter/confirm)/?$',
      '~ ^/(forgot-password|dashboard|team/join)/?$',
      '~ ^/((admin|studio|account|deals|messages|billing|github)(/.*)?|(listings|login|signup|profile|watchlist|terms|privacy)/?)$',
      '/',
    ])
  })

  it('does not proxy the metrics endpoint', () => {
    expect(nginx).not.toContain('metrics')
  })

  it('has the same upload limit', () => {
    const limits = [...nginx.matchAll(/client_max_body_size\s+(\d+)m;/g)].map((m) => Number(m[1]))
    expect(limits.length).toBeGreaterThan(0)
    for (const mib of limits) expect(mib * 1024 * 1024).toBe(API_BODY_LIMIT)
  })
})

describe('app.tsx', () => {
  // A page missing from nginx.conf and src/routes.ts still opens, but with a
  // 404 status, so search engines drop it.
  it('has no page that would answer 404', () => {
    // /admin's children are nested deeper and relative; all of /admin/ is the app's.
    const paths = [...app.matchAll(/^ {10,12}<Route path="([^"*]+)"/gm)].map((m) => `/${m[1]!.replace(/:\w+/g, 'abc')}`)
    expect(paths.length).toBeGreaterThan(50)
    expect(paths).toContain('/admin')
    expect(paths).toContain('/studio/settings')
    expect(paths.filter((path) => route(path).kind === 'file')).toEqual([])
  })
})
