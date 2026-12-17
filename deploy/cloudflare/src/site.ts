// The site: static files, the proxy to the API and the SEO fallback. It stands
// in for nginx (clients/web/nginx.conf) and knows nothing about Cloudflare's
// runtime beyond Request and Response, so it can be tested directly.

import { apiRequestHeaders, withHeaders, type ReferrerPolicy } from './headers'
import { DEFAULT_BODY_LIMIT, route } from './routes'

export interface Fetcher {
  fetch(request: Request): Promise<Response>
}

export interface SiteOptions {
  api: Fetcher
  assets: Fetcher
  /** Redirect plain HTTP to HTTPS. Off for local development. */
  redirectHttp: boolean
  /** Ask search engines to stay away (staging). */
  noindex: boolean
  /** How long a page waits for its meta tags before serving the plain shell. */
  seoTimeoutMs?: number
}

const STRICT: ReferrerPolicy = 'strict-origin-when-cross-origin'
const SEO_TIMEOUT_MS = 10_000
const FALLBACK_STATUSES = new Set([500, 502, 503, 504])

export async function handleRequest(request: Request, options: SiteOptions): Promise<Response> {
  const response = await respond(request, options)
  if (!options.noindex) return response
  const out = new Response(response.body, response)
  out.headers.set('X-Robots-Tag', 'noindex, nofollow')
  return out
}

async function respond(request: Request, options: SiteOptions): Promise<Response> {
  const url = new URL(request.url)
  if (options.redirectHttp && url.protocol === 'http:') {
    url.protocol = 'https:'
    // 308 keeps the method, so a webhook sent to http isn't turned into a GET.
    return withHeaders(new Response(null, { status: 308, headers: { Location: url.href } }), STRICT)
  }

  const target = route(url.pathname)
  switch (target.kind) {
    case 'bad-request':
      return text(400, 'Bad request')
    case 'api':
      return proxy(request, url, options.api, target.maxBodyBytes)
    case 'ready':
      return ready(url, options.api)
    case 'metrics':
      return metrics(request, url, options.api)
    case 'seo':
      return seo(request, url, target.path, options)
    case 'asset':
      return asset(request, options.assets)
    case 'token-page':
      return shell(request, url, options.assets, 'no-referrer')
    case 'unlisted-page':
      return shell(request, url, options.assets, STRICT, { 'X-Robots-Tag': 'noindex' })
    case 'app':
      return shell(request, url, options.assets, STRICT)
    case 'file':
      return file(request, url, options.assets)
    default: {
      const unknown: never = target
      throw new Error(`unknown route ${JSON.stringify(unknown)}`)
    }
  }
}

/** Sends the request to the API, refusing bodies over the limit. */
async function proxy(request: Request, url: URL, api: Fetcher, limit: number): Promise<Response> {
  const declared = Number(request.headers.get('Content-Length') ?? '0')
  if (declared > limit) return tooLarge()

  let body = request.body
  let overflowed = false
  // A body sent without a length is counted as it streams through.
  if (body && !request.headers.has('Content-Length')) {
    let seen = 0
    body = body.pipeThrough(
      new TransformStream<Uint8Array, Uint8Array>({
        transform(chunk, controller) {
          seen += chunk.byteLength
          if (seen > limit) {
            overflowed = true
            controller.error(new Error('request body too large'))
            return
          }
          controller.enqueue(chunk)
        },
      }),
    )
  }

  const forwarded = new Request(url.href, {
    method: request.method,
    headers: apiRequestHeaders(request.headers),
    body,
    // The visitor follows redirects (OAuth callbacks, old listing addresses).
    redirect: 'manual',
    // Required for a streaming body outside the Workers runtime.
    ...(body ? { duplex: 'half' } : {}),
  })
  try {
    const response = await api.fetch(forwarded)
    if (overflowed) return tooLarge()
    return withHeaders(response, STRICT)
  } catch {
    // The error is not logged: it can quote the URL, which may hold a secret.
    return overflowed ? tooLarge() : unavailable(502)
  }
}

async function ready(url: URL, api: Fetcher): Promise<Response> {
  try {
    const response = await api.fetch(new Request(`${url.origin}/health/ready`))
    return withHeaders(response, STRICT, { 'Cache-Control': 'no-store' })
  } catch {
    return unavailable(503)
  }
}

/** The API's /metrics. Never cached, and nothing from the query goes with it. */
async function metrics(request: Request, url: URL, api: Fetcher): Promise<Response> {
  if (request.method !== 'GET' && request.method !== 'HEAD') return notAllowed()
  const target = new URL(`${url.origin}/metrics`)
  const response = await proxy(new Request(target.href, request), target, api, DEFAULT_BODY_LIMIT)
  const out = new Response(response.body, response)
  out.headers.set('Cache-Control', 'no-store')
  return out
}

/** The page's own query string, sent to the SEO renderer (as nginx does). */
const ORIGINAL_QUERY_HEADER = 'X-Original-Query'

async function seo(request: Request, url: URL, path: string, options: SiteOptions): Promise<Response> {
  // Like nginx, the page's own query string is not part of the renderer's
  // path: it goes in X-Original-Query, which the API reads only to carry it
  // onto a 301 (a renamed listing keeps ?src= and utm_* tags). A copy the
  // client sent is dropped first.
  const render = new URL(`${url.origin}/api/v1/seo/render?path=${path}`)
  const forward = new Request(render.href, request)
  forward.headers.delete(ORIGINAL_QUERY_HEADER)
  const query = url.search.slice(1)
  if (query) forward.headers.set(ORIGINAL_QUERY_HEADER, query)
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    const response = await Promise.race([
      proxy(forward, render, options.api, DEFAULT_BODY_LIMIT),
      new Promise<null>((resolve) => {
        timer = setTimeout(() => resolve(null), options.seoTimeoutMs ?? SEO_TIMEOUT_MS)
      }),
    ])
    if (response && !FALLBACK_STATUSES.has(response.status)) return response
    await response?.body?.cancel()
  } finally {
    if (timer !== undefined) clearTimeout(timer)
  }
  // The API is down or slow: the plain shell still loads the app.
  return shell(new Request(url.href), url, options.assets, 'no-referrer')
}

/** index.html, whatever path was asked for. */
async function shell(
  request: Request,
  url: URL,
  assets: Fetcher,
  referrer: ReferrerPolicy,
  extra: Record<string, string> = {},
): Promise<Response> {
  if (request.method !== 'GET' && request.method !== 'HEAD') return notAllowed()
  const response = await assets.fetch(new Request(`${url.origin}/index.html`, request))
  return withHeaders(response, referrer, { 'Cache-Control': 'no-cache', ...extra })
}

/** A static file, or the app's "Page not found" with a real 404 status. */
async function file(request: Request, url: URL, assets: Fetcher): Promise<Response> {
  if (request.method !== 'GET' && request.method !== 'HEAD') return notAllowed()
  const response = await assets.fetch(request)
  if (response.status === 404) {
    await response.body?.cancel()
    const page = await shell(request, url, assets, STRICT)
    return new Response(page.body, { status: 404, headers: page.headers })
  }
  return withHeaders(response, STRICT, { 'Cache-Control': 'no-cache' })
}

async function asset(request: Request, assets: Fetcher): Promise<Response> {
  if (request.method !== 'GET' && request.method !== 'HEAD') return notAllowed()
  const response = await assets.fetch(request)
  if (response.status >= 400) {
    await response.body?.cancel()
    // Not cached: during a deploy the file may exist a moment later.
    return text(response.status, 'Not found', { 'Cache-Control': 'no-store' })
  }
  return withHeaders(response, STRICT, { 'Cache-Control': 'public, immutable, max-age=31536000' })
}

function text(status: number, body: string, extra: Record<string, string> = {}): Response {
  return withHeaders(
    new Response(body, { status, headers: { 'Content-Type': 'text/plain; charset=utf-8' } }),
    STRICT,
    extra,
  )
}

function notAllowed(): Response {
  return text(405, 'Method not allowed', { Allow: 'GET, HEAD' })
}

/** An error in the API's own shape, which the SPA knows how to show. */
export function apiError(
  status: number,
  code: string,
  message: string,
  extra: Record<string, string> = {},
): Response {
  return new Response(JSON.stringify({ error: { code, message } }), {
    status,
    headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store', ...extra },
  })
}

function tooLarge(): Response {
  return withHeaders(apiError(413, 'PAYLOAD_TOO_LARGE', 'That upload is too large.'), STRICT)
}

function unavailable(status: 502 | 503): Response {
  return withHeaders(
    apiError(status, 'UNAVAILABLE', 'Product Exit is restarting. Try again in a moment.', {
      'Retry-After': '5',
    }),
    STRICT,
  )
}
