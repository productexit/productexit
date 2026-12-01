import { readFileSync } from 'node:fs'

import { describe, expect, it } from 'vitest'

import { apiRequestHeaders, SECURITY_HEADERS } from '../src/headers'

const conf = readFileSync(
  new URL('../../../clients/web/security-headers.conf', import.meta.url),
  'utf8',
)

describe('security headers', () => {
  it('match clients/web/security-headers.conf', () => {
    const lines = conf.split('\n').filter((line) => line.startsWith('add_header'))
    const parsed = lines.map((line) => {
      const match = /^add_header\s+(\S+)\s+(?:"(.*)"|'(.*)'|(\S+))\s+always;$/.exec(line)
      expect(match, line).not.toBeNull()
      return [match![1], match![2] ?? match![3] ?? match![4]]
    })
    expect(SECURITY_HEADERS).toEqual(parsed)
  })
})

describe('content security policy', () => {
  it('lets the app send error reports to Sentry', () => {
    const csp = SECURITY_HEADERS.find(([name]) => name.startsWith('Content-Security-Policy'))![1]
    const connect = csp.split('; ').find((directive) => directive.startsWith('connect-src '))!
    expect(connect.split(' ')).toContain('https://*.ingest.us.sentry.io')
  })
})

describe('apiRequestHeaders', () => {
  const spoofed = {
    'X-Proxy-Secret': 'guess',
    'x-proxy-client-ip': '6.6.6.6',
    'X-Forwarded-For': '6.6.6.6',
    'X-Forwarded-Host': 'evil.test',
    'X-Forwarded-Proto': 'http',
    'X-Real-IP': '6.6.6.6',
    Forwarded: 'for=6.6.6.6',
    Authorization: 'Bearer token',
    Cookie: 'a=b',
  }

  it('takes the client address only from CF-Connecting-IP', () => {
    const out = apiRequestHeaders(new Headers({ ...spoofed, 'CF-Connecting-IP': '198.51.100.7' }))
    expect(out.get('X-Proxy-Client-Ip')).toBe('198.51.100.7')
    expect(out.get('X-Forwarded-For')).toBe('198.51.100.7')
    expect(out.get('X-Forwarded-Proto')).toBe('https')
    expect(out.get('X-Proxy-Secret')).toBeNull()
    expect(out.get('X-Real-IP')).toBeNull()
    expect(out.get('Forwarded')).toBeNull()
    expect(out.get('X-Forwarded-Host')).toBeNull()
    expect(out.get('Authorization')).toBe('Bearer token')
    expect(out.get('Cookie')).toBe('a=b')
  })

  it('sends no address when Cloudflare sent none', () => {
    const out = apiRequestHeaders(new Headers(spoofed))
    expect(out.get('X-Proxy-Client-Ip')).toBeNull()
    expect(out.get('X-Forwarded-For')).toBeNull()
  })
})
