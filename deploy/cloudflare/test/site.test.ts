import { describe, expect, it } from 'vitest'

import { handleRequest, type SiteOptions } from '../src/site'

interface Setup {
  api?: (request: Request) => Response | Promise<Response>
  files?: Record<string, string>
  options?: Partial<SiteOptions>
}

function site({ api, files = { '/index.html': '<html>shell</html>' }, options }: Setup = {}) {
  const calls: Request[] = []
  const assetCalls: string[] = []
  const config: SiteOptions = {
    api: {
      fetch: async (request) => {
        calls.push(request)
        return api ? api(request) : new Response('api', { status: 200 })
      },
    },
    assets: {
      fetch: async (request) => {
        const path = new URL(request.url).pathname
        assetCalls.push(path)
        const body = files[path]
        return body === undefined ? new Response('nope', { status: 404 }) : new Response(body)
      },
    },
    redirectHttp: true,
    noindex: false,
    ...options,
  }
  const send = (path: string, init?: RequestInit) =>
    handleRequest(new Request(`https://www.example.com${path}`, init), config)
  return { send, calls, assetCalls, config }
}

function expectSecure(response: Response, referrer = 'strict-origin-when-cross-origin') {
  expect(response.headers.get('X-Frame-Options')).toBe('DENY')
  expect(response.headers.get('Strict-Transport-Security')).toContain('max-age=31536000')
  expect(response.headers.get('Content-Security-Policy-Report-Only')).toContain("default-src 'self'")
  expect(response.headers.get('Referrer-Policy')).toBe(referrer)
}

function stream(chunks: number, size: number): ReadableStream<Uint8Array> {
  let sent = 0
  return new ReadableStream({
    pull(controller) {
      if (sent++ >= chunks) return controller.close()
      controller.enqueue(new Uint8Array(size))
    },
  })
}

describe('proxying to the API', () => {
  it('keeps the path, query, method and body, and adds security headers', async () => {
    const { send, calls } = site({
      api: async (r) => new Response(await r.text(), { status: 201 }),
    })
    const response = await send('/api/v1/listings?q=a%20b', {
      method: 'POST',
      body: 'hello',
      headers: { 'CF-Connecting-IP': '198.51.100.7', 'X-Forwarded-For': '6.6.6.6' },
    })
    expect(response.status).toBe(201)
    expect(await response.text()).toBe('hello')
    expect(calls[0]!.url).toBe('https://www.example.com/api/v1/listings?q=a%20b')
    expect(calls[0]!.method).toBe('POST')
    expect(calls[0]!.redirect).toBe('manual')
    expect(calls[0]!.headers.get('X-Forwarded-For')).toBe('198.51.100.7')
    expectSecure(response)
  })

  it('passes redirects and cookies through', async () => {
    const { send } = site({
      api: () =>
        new Response(null, {
          status: 302,
          headers: { Location: '/signup', 'Set-Cookie': 'ref=abc; Path=/' },
        }),
    })
    const response = await send('/r/AbCd1234')
    expect(response.status).toBe(302)
    expect(response.headers.get('Location')).toBe('/signup')
    expect(response.headers.get('Set-Cookie')).toBe('ref=abc; Path=/')
  })

  it('refuses a declared body over the limit without calling the API', async () => {
    const { send, calls } = site()
    const big = await send('/api/v1/x', {
      method: 'POST',
      body: 'x',
      headers: { 'Content-Length': String(52 * 1024 * 1024 + 1) },
    })
    expect(big.status).toBe(413)
    const small = await send('/public-api/v1/listings', {
      method: 'POST',
      body: 'x',
      headers: { 'Content-Length': String(1024 * 1024 + 1) },
    })
    expect(small.status).toBe(413)
    expectSecure(small)
    expect(calls).toHaveLength(0)
  })

  it('counts a body sent without a length', async () => {
    const drain = async (r: Request) => new Response(String((await r.arrayBuffer()).byteLength))
    const { send } = site({ api: drain })
    const ok = await send('/public-api/x', {
      method: 'POST',
      body: stream(4, 1024),
      duplex: 'half',
    } as RequestInit)
    expect(await ok.text()).toBe('4096')
    const over = await send('/public-api/x', {
      method: 'POST',
      body: stream(1025, 1024),
      duplex: 'half',
    } as RequestInit)
    expect(over.status).toBe(413)
  })

  it('answers in the API error shape when the API cannot be reached', async () => {
    const { send } = site({
      api: () => {
        throw new Error('boom /api/v1/webhooks/escrowcom/s3cret')
      },
    })
    const response = await send('/api/v1/webhooks/escrowcom/s3cret', { method: 'POST' })
    expect(response.status).toBe(502)
    const body = await response.text()
    expect(JSON.parse(body).error.code).toBe('UNAVAILABLE')
    expect(body).not.toContain('s3cret')
  })

  it('exposes readiness without caching', async () => {
    const { send, calls } = site()
    const response = await send('/_edge/ready')
    expect(new URL(calls[0]!.url).pathname).toBe('/health/ready')
    expect(response.headers.get('Cache-Control')).toBe('no-store')
  })
})

describe('metrics', () => {
  it('passes the token to the API and is never cached', async () => {
    const { send, calls } = site({
      api: () => new Response('productexit_up 1', { headers: { 'Cache-Control': 'public' } }),
    })
    const response = await send('/_edge/metrics?token=in-query', {
      headers: { Authorization: 'Bearer scrape-token' },
    })
    expect(calls[0]!.url).toBe('https://www.example.com/metrics')
    expect(calls[0]!.headers.get('Authorization')).toBe('Bearer scrape-token')
    expect(response.status).toBe(200)
    expect(response.headers.get('Cache-Control')).toBe('no-store')
    expectSecure(response)
  })

  it.each([401, 404])('passes the API\'s %i through', async (status) => {
    const { send } = site({ api: () => new Response('no', { status }) })
    const response = await send('/_edge/metrics')
    expect(response.status).toBe(status)
    expect(response.headers.get('Cache-Control')).toBe('no-store')
  })

  it('accepts reads only', async () => {
    const { send, calls } = site()
    expect((await send('/_edge/metrics', { method: 'POST' })).status).toBe(405)
    expect(calls).toEqual([])
  })

  it('does not reach the API at /metrics', async () => {
    const { send, calls } = site()
    const response = await send('/metrics', { headers: { Authorization: 'Bearer scrape-token' } })
    expect(await response.text()).toBe('<html>shell</html>')
    expect(calls).toEqual([])
  })
})

describe('public pages', () => {
  it('asks the API to render them, without the page query', async () => {
    const { send, calls } = site({ api: () => new Response('<html>meta</html>') })
    const response = await send('/listings/saas-business-1a2b3c4d?share=abc&path=/evil')
    expect(calls[0]!.url).toBe(
      'https://www.example.com/api/v1/seo/render?path=/listings/saas-business-1a2b3c4d',
    )
    expect(await response.text()).toBe('<html>meta</html>')
    expectSecure(response)
  })

  it('sends the page query in X-Original-Query, never a client copy', async () => {
    const { send, calls } = site()
    await send('/listings/old-1a2b3c4d?src=boost&utm_source=meta', {
      headers: { 'X-Original-Query': 'evil=1' },
    })
    expect(calls[0]!.url).toBe('https://www.example.com/api/v1/seo/render?path=/listings/old-1a2b3c4d')
    expect(calls[0]!.headers.get('X-Original-Query')).toBe('src=boost&utm_source=meta')
    await send('/c/saas', { headers: { 'X-Original-Query': 'evil=1' } })
    expect(calls[1]!.headers.has('X-Original-Query')).toBe(false)
  })

  it('renders the home page', async () => {
    const { send, calls } = site()
    await send('/')
    expect(calls[0]!.url).toBe('https://www.example.com/api/v1/seo/render?path=/')
  })

  it.each([301, 404])('passes a %i from the renderer through', async (status) => {
    const { send, assetCalls } = site({
      api: () => new Response(null, { status, headers: { Location: '/listings/x' } }),
    })
    expect((await send('/listings/old')).status).toBe(status)
    expect(assetCalls).toEqual([])
  })

  it.each([500, 502, 503, 504])('serves the plain shell on a %i', async (status) => {
    const { send, assetCalls } = site({ api: () => new Response('err', { status }) })
    const response = await send('/c/saas')
    expect(response.status).toBe(200)
    expect(await response.text()).toBe('<html>shell</html>')
    expect(assetCalls).toEqual(['/index.html'])
    expect(response.headers.get('Cache-Control')).toBe('no-cache')
    expectSecure(response, 'no-referrer')
  })

  it('serves the plain shell when the API throws or is slow', async () => {
    const down = site({
      api: () => {
        throw new Error('down')
      },
    })
    expect(await (await down.send('/')).text()).toBe('<html>shell</html>')
    const slow = site({
      api: () => new Promise<Response>(() => {}),
      options: { seoTimeoutMs: 5 },
    })
    expect(await (await slow.send('/guides')).text()).toBe('<html>shell</html>')
  })
})

describe('static files', () => {
  const files = {
    '/index.html': '<html>shell</html>',
    '/assets/app-123.js': 'js',
    '/favicon.svg': '<svg/>',
  }

  it('caches hashed assets for a year', async () => {
    const response = await site({ files }).send('/assets/app-123.js')
    expect(response.headers.get('Cache-Control')).toBe('public, immutable, max-age=31536000')
    expectSecure(response)
  })

  it('does not fall back to the shell, or cache, a missing asset', async () => {
    const response = await site({ files }).send('/assets/gone.js')
    expect(response.status).toBe(404)
    expect(response.headers.get('Cache-Control')).toBe('no-store')
    expectSecure(response)
  })

  it.each(['/reset-password', '/verify-email', '/newsletter/confirm'])(
    '%s never sends its token on',
    async (path) => {
      const { send, calls } = site({ files })
      const response = await send(`${path}?token=abc`)
      expect(await response.text()).toBe('<html>shell</html>')
      expect(response.headers.get('Cache-Control')).toBe('no-cache')
      expectSecure(response, 'no-referrer')
      expect(calls).toHaveLength(0)
    },
  )

  it('serves a file, and the shell for an app route', async () => {
    const { send } = site({ files })
    const file = await send('/favicon.svg')
    expect(await file.text()).toBe('<svg/>')
    expect(file.headers.get('Cache-Control')).toBe('no-cache')
    const page = await send('/studio/listings/1')
    expect(page.status).toBe(200)
    expect(await page.text()).toBe('<html>shell</html>')
    expectSecure(page)
  })

  it('answers 404 with the app for an address that does not exist', async () => {
    const response = await site({ files }).send('/no-such-page')
    expect(response.status).toBe(404)
    expect(await response.text()).toBe('<html>shell</html>')
    expect(response.headers.get('Cache-Control')).toBe('no-cache')
    expectSecure(response)
  })

  it('keeps pages with nothing to search for out of search engines', async () => {
    for (const path of ['/forgot-password', '/dashboard', '/team/join']) {
      const response = await site({ files }).send(path)
      expect(response.status).toBe(200)
      expect(response.headers.get('X-Robots-Tag')).toBe('noindex')
      expectSecure(response)
    }
    expect((await site({ files }).send('/login')).headers.has('X-Robots-Tag')).toBe(false)
  })

  it('refuses to write to a static path', async () => {
    expect((await site({ files }).send('/login', { method: 'POST' })).status).toBe(405)
  })
})

describe('the edge', () => {
  it('redirects HTTP to HTTPS, keeping the method', async () => {
    const { config, calls } = site()
    const response = await handleRequest(
      new Request('http://www.example.com/api/v1/x?a=1', { method: 'POST' }),
      config,
    )
    expect(response.status).toBe(308)
    expect(response.headers.get('Location')).toBe('https://www.example.com/api/v1/x?a=1')
    expect(calls).toHaveLength(0)
  })

  it('marks staging as not for search engines', async () => {
    const { send } = site({ options: { noindex: true } })
    expect((await send('/login')).headers.get('X-Robots-Tag')).toBe('noindex, nofollow')
    expect((await send('/api/v1/x')).headers.get('X-Robots-Tag')).toBe('noindex, nofollow')
  })
})
