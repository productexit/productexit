/**
 * Reports unhandled errors to Sentry. Off unless VITE_SENTRY_DSN was set at
 * build time. This module stays tiny: the SDK and the scrubbing are in
 * error-reporter.ts, loaded once the page is idle or when the first error
 * happens, and errors raised before then wait in a short queue.
 */
import { ApiError } from './api'

export type ErrorSource = 'boundary' | 'unhandled' | 'rejection'

export type Reporter = { capture(error: unknown, source: ErrorSource, route: string): void }

export type ErrorTrackingOptions = {
  dsn: string
  environment: string
  release?: string
}

type Loader = (options: ErrorTrackingOptions) => Promise<Reporter>

/** One broken page must not use up the project's quota. */
const MAX_REPORTS = 20
const IDLE_DELAY_MS = 3000

const loadReporter: Loader = async (options) => (await import('./error-reporter')).createReporter(options)

let report: ((error: unknown, source: ErrorSource) => void) | null = null

/** Sends an error that was caught, such as by an error boundary. Does nothing when tracking is off. */
export function reportError(error: unknown, source: ErrorSource) {
  report?.(error, source)
}

/** Expected failures: a refused request, or one the visitor navigated away from. */
function isExpected(error: unknown) {
  if (error instanceof ApiError) return error.status < 500
  // A DOMException, which isn't an Error everywhere.
  return typeof error === 'object' && error !== null && 'name' in error && error.name === 'AbortError'
}

function optionsFromEnv(): ErrorTrackingOptions {
  return {
    dsn: import.meta.env.VITE_SENTRY_DSN ?? '',
    environment: import.meta.env.VITE_SENTRY_ENVIRONMENT || import.meta.env.MODE,
    release: import.meta.env.VITE_SENTRY_RELEASE || undefined,
  }
}

/** Starts listening for unhandled errors. Returns a function that stops. */
export function initErrorTracking(options = optionsFromEnv(), load: Loader = loadReporter): () => void {
  if (!options.dsn) return () => {}

  let reporter: Promise<Reporter | null> | null = null
  const seen = new Set<unknown>()
  let sent = 0

  const ready = () => {
    reporter ??= load(options).catch(() => {
      // Offline, or the chunk went away in a deploy: try again next time.
      reporter = null
      return null
    })
    return reporter
  }

  const capture = (error: unknown, source: ErrorSource) => {
    if (error == null || isExpected(error) || seen.has(error) || sent >= MAX_REPORTS) return
    seen.add(error)
    sent += 1
    // Read now: the visitor may have moved on by the time the SDK has loaded.
    const route = window.location.pathname
    void ready()
      .then((r) => r?.capture(error, source, route))
      .catch(() => {
        // Reporting must never raise another unhandled error.
      })
  }

  // Cross-origin and extension noise has no error object, so it is skipped.
  const onError = (event: ErrorEvent) => capture(event.error, 'unhandled')
  const onRejection = (event: PromiseRejectionEvent) => capture(event.reason, 'rejection')
  window.addEventListener('error', onError)
  window.addEventListener('unhandledrejection', onRejection)
  report = capture

  const idle = window.setTimeout(() => void ready(), IDLE_DELAY_MS)

  return () => {
    window.clearTimeout(idle)
    window.removeEventListener('error', onError)
    window.removeEventListener('unhandledrejection', onRejection)
    report = null
  }
}
