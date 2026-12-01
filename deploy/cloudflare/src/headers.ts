// Response security headers and the request headers passed to the API.

/**
 * The same headers as clients/web/security-headers.conf (test/headers.test.ts
 * compares them). Referrer-Policy depends on the route, so it isn't here.
 */
export const SECURITY_HEADERS: ReadonlyArray<readonly [string, string]> = [
  ['X-Content-Type-Options', 'nosniff'],
  ['X-Frame-Options', 'DENY'],
  ['Strict-Transport-Security', 'max-age=31536000; includeSubDomains'],
  ['Permissions-Policy', 'camera=(), microphone=(), geolocation=(), payment=()'],
  ['Cross-Origin-Opener-Policy', 'same-origin'],
  ['Reporting-Endpoints', 'csp="/api/v1/csp-report"'],
  [
    'Content-Security-Policy-Report-Only',
    "default-src 'self'; script-src 'self' https://plausible.io https://challenges.cloudflare.com; style-src 'self' 'unsafe-inline'; font-src 'self' data:; img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self' https://plausible.io https://*.ingest.sentry.io https://*.ingest.us.sentry.io https://*.ingest.de.sentry.io; frame-src https://www.youtube-nocookie.com https://player.vimeo.com https://www.loom.com https://challenges.cloudflare.com; frame-ancestors 'none'; form-action 'self' https://checkout.stripe.com; base-uri 'self'; object-src 'none'; report-to csp; report-uri /api/v1/csp-report",
  ],
]

export type ReferrerPolicy = 'strict-origin-when-cross-origin' | 'no-referrer'

/** Copies the response and sets the security headers, plus any extras. */
export function withHeaders(
  response: Response,
  referrer: ReferrerPolicy,
  extra: Record<string, string> = {},
): Response {
  const out = new Response(response.body, response)
  for (const [name, value] of SECURITY_HEADERS) out.headers.set(name, value)
  out.headers.set('Referrer-Policy', referrer)
  for (const [name, value] of Object.entries(extra)) out.headers.set(name, value)
  return out
}

/** The API reads the client address from these, only with the proxy secret. */
export const PROXY_SECRET_HEADER = 'X-Proxy-Secret'
export const PROXY_CLIENT_IP_HEADER = 'X-Proxy-Client-Ip'

/** Headers a visitor could use to claim another address. */
const CLIENT_ADDRESS_HEADERS = [
  PROXY_SECRET_HEADER,
  PROXY_CLIENT_IP_HEADER,
  'Forwarded',
  'X-Forwarded-For',
  'X-Forwarded-Host',
  'X-Forwarded-Proto',
  'X-Real-IP',
]

/**
 * Builds the headers for a request to the API. Whatever the visitor sent about
 * their own address is dropped. CF-Connecting-IP is written by Cloudflare's
 * edge, replacing anything the visitor put there. Without it the API sees no
 * client address and counts the request against the proxy's own.
 */
export function apiRequestHeaders(incoming: Headers): Headers {
  const headers = new Headers(incoming)
  for (const name of CLIENT_ADDRESS_HEADERS) headers.delete(name)
  const ip = incoming.get('CF-Connecting-IP')?.trim()
  if (ip) {
    headers.set(PROXY_CLIENT_IP_HEADER, ip)
    headers.set('X-Forwarded-For', ip)
  }
  headers.set('X-Forwarded-Proto', 'https')
  return headers
}
