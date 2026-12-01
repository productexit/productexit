/**
 * Removes personal data and secrets from error reports before they leave the
 * browser. Mirrors server/internal/errtrack/scrub.go: change them together.
 */

const REDACTED = '[redacted]'
const MAX_LENGTH = 1000
const MAX_QUOTED = 40

const UUID = /[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}/g
const WHOLE_UUID = new RegExp(`^${UUID.source}$`)

const RULES: ReadonlyArray<readonly [RegExp, string]> = [
  // The query string or fragment of a path that isn't a full URL.
  [/(\/[^\s"'?#]*)[?#][^\s"']*/g, '$1'],
  [/\?[A-Za-z0-9_-]+=[^\s"']*/g, ''],
  [/\b(authorization|set-cookie|cookie|x-proxy-secret)(["']?\s*[:=]\s*)[^\r\n]+/gi, `$1$2${REDACTED}`],
  [/\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{6,}/gi, `$1 ${REDACTED}`],
  [
    /\b([A-Za-z0-9_-]*(?:token|secret|password|passwd|api[_-]?key|signature|share|session[_-]?id)[A-Za-z0-9_-]*)(["']?\s*[:=]\s*["']?)[^\s"'&,;)}\]]+/gi,
    `$1$2${REDACTED}`,
  ],
  [/[A-Za-z0-9._%+'-]+(?:@|%40)[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+/g, '[email]'],
  [/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*/g, '[token]'],
  [/\b(?:sk|rk|pk|whsec|ghp|gho|ghu|ghs|ghr|github_pat|pdl)_[A-Za-z0-9_]{8,}/g, REDACTED],
  [/\b(?:\d{1,3}\.){3}\d{1,3}\b/g, '[ip]'],
  // JSON.parse quotes the start of the text it couldn't read.
  [/(Unexpected (?:token|non-whitespace character))[\s\S]*?is not valid JSON/g, '$1 in a response that is not valid JSON'],
]

function looksSecret(value: string) {
  if (WHOLE_UUID.test(value)) return false
  return /\d/.test(value) || (value.length >= 32 && /[A-Z]/.test(value) && /[a-z]/.test(value))
}

/** A path with ids and credentials replaced, and no query or fragment. */
export function redactPath(path: string): string {
  const bare = path.split(/[?#]/)[0] ?? ''
  return bare
    .replace(/(\/webhooks\/escrowcom\/)[^/]+/, '$1{token}')
    .replace(/^\/r\/[^/]+/, '/r/:code')
    .replace(UUID, ':id')
    .split('/')
    .map((segment) => {
      if (/@|%40/i.test(segment)) return ':email'
      return segment.length >= 20 && /\d/.test(segment) ? ':token' : segment
    })
    .join('/')
}

/** A stack frame's file: build assets keep their name, pages lose anything private. */
export function scrubFileName(file: string): string {
  let url: URL
  try {
    url = new URL(file)
  } catch {
    return scrub(file)
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') return url.protocol
  const path = url.pathname.startsWith('/assets/') ? url.pathname : redactPath(url.pathname)
  return `${url.origin}${path}`
}

/** Free text, such as an error message. */
export function scrub(text: string): string {
  let out = text.slice(0, MAX_LENGTH * 4)
  // Full URLs keep their origin and a redacted path: no user, query or fragment.
  out = out.replace(/\b[a-z][a-z0-9+.-]*:\/\/[^\s"'<>`]+/gi, (match) => {
    const trail = /[.,:;)\]}]+$/.exec(match)?.[0] ?? ''
    return scrubFileName(match.slice(0, match.length - trail.length)) + trail
  })
  for (const [pattern, replacement] of RULES) out = out.replace(pattern, replacement)
  out = out.replace(/"([^"\n]*)"/g, (quoted: string, inner: string) => {
    if (inner.includes('://') && !/[ \t@<>{}]/.test(inner)) return quoted
    return inner.length > MAX_QUOTED || /[ \t@<>{}]/.test(inner) ? '"[quoted]"' : quoted
  })
  out = out.replace(/[A-Za-z0-9_-]{24,}/g, (value) => (looksSecret(value) ? REDACTED : value))
  return out.length > MAX_LENGTH ? `${out.slice(0, MAX_LENGTH)}…` : out
}
