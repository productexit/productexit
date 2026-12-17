// The path routing of clients/web/nginx.conf, for the Worker. test/routes.test.ts
// fails when nginx.conf gains or loses a location, so change them together.

export type Route =
  /** Proxied to the API with the original path and query. */
  | { kind: 'api'; maxBodyBytes: number }
  /** A public page: the API returns index.html with that page's meta tags. */
  | { kind: 'seo'; path: string }
  /** Whether the API can reach its database, for deploy checks and uptime. */
  | { kind: 'ready' }
  /** The API's Prometheus metrics, for a scraper holding METRICS_TOKEN. */
  | { kind: 'metrics' }
  /** A hashed build file: cached for a year, 404 when missing. */
  | { kind: 'asset' }
  /** A page whose URL carries a token: the plain shell, no referrer. */
  | { kind: 'token-page' }
  /** An app page search engines shouldn't list: the plain shell, noindex. */
  | { kind: 'unlisted-page' }
  /** One of the app's other pages: the plain shell. */
  | { kind: 'app' }
  /** A static file, or the shell with a 404 for an address that doesn't exist. */
  | { kind: 'file' }
  /** A path that isn't valid percent-encoding. */
  | { kind: 'bad-request' }

const MIB = 1024 * 1024
/** nginx `client_max_body_size 52m` on /api/. */
export const API_BODY_LIMIT = 52 * MIB
/** nginx's default, which applies to every other proxied location. */
export const DEFAULT_BODY_LIMIT = MIB

const REFERRAL = /^\/r\/[A-Za-z0-9]{8}$/
const SEO_PATHS = [
  /^\/(listings|u|c)\/[A-Za-z0-9._~-]+\/?$/,
  /^\/legal\/[A-Za-z0-9._~/-]+$/,
  /^\/((sold|guides)(\/[A-Za-z0-9._~/-]*)?|(valuation|pricing|newsletter|help)\/?)$/,
]
const TOKEN_PAGE = /^\/(reset-password|verify-email|newsletter\/confirm)\/?$/
const UNLISTED_PAGE = /^\/(forgot-password|dashboard|team\/join)\/?$/
const APP_PAGE =
  /^\/((admin|studio|account|deals|messages|billing|github)(\/.*)?|(listings|login|signup|profile|watchlist|terms|privacy)\/?)$/

/**
 * Decodes a URL path the way nginx builds $uri: percent-decoded, repeated
 * slashes merged and dot segments resolved. Returns null for bad encoding.
 */
export function normalizePath(pathname: string): string | null {
  let decoded: string
  try {
    decoded = decodeURIComponent(pathname)
  } catch {
    return null
  }
  if (decoded.includes('\0')) return null
  const out: string[] = []
  const parts = decoded.split('/')
  for (const part of parts) {
    if (part === '' || part === '.') continue
    if (part === '..') {
      if (out.length === 0) return null
      out.pop()
      continue
    }
    out.push(part)
  }
  const last = parts[parts.length - 1]
  const trailing = out.length > 0 && (last === '' || last === '.' || last === '..')
  return `/${out.join('/')}${trailing ? '/' : ''}`
}

/** Picks the route for a request path, still percent-encoded. */
export function route(pathname: string): Route {
  const path = normalizePath(pathname)
  if (path === null) return { kind: 'bad-request' }

  if (path === '/_edge/ready' || path === '/health/ready') return { kind: 'ready' }
  // The only public way to /metrics here: there is no private network to the
  // container. The API checks the token, and answers 404 when none is set.
  if (path === '/_edge/metrics') return { kind: 'metrics' }
  if (path.startsWith('/api/')) return { kind: 'api', maxBodyBytes: API_BODY_LIMIT }
  if (
    path.startsWith('/public-api/') ||
    path === '/robots.txt' ||
    path === '/sitemap.xml' ||
    path.startsWith('/sitemaps/') ||
    REFERRAL.test(path)
  ) {
    return { kind: 'api', maxBodyBytes: DEFAULT_BODY_LIMIT }
  }
  // Only the characters a slug or id can contain reach the SEO renderer.
  if (path === '/' || SEO_PATHS.some((pattern) => pattern.test(path))) return { kind: 'seo', path }
  if (path.startsWith('/assets/')) return { kind: 'asset' }
  if (TOKEN_PAGE.test(path)) return { kind: 'token-page' }
  if (UNLISTED_PAGE.test(path)) return { kind: 'unlisted-page' }
  if (APP_PAGE.test(path)) return { kind: 'app' }
  return { kind: 'file' }
}
