/**
 * The Sentry half of error tracking, in its own chunk. No default integrations
 * are installed, so the SDK collects no breadcrumbs, request details or user,
 * and sanitizeEvent rebuilds each event from an allowlist before it is sent.
 */
import { BrowserClient, defaultStackParser, makeFetchTransport, Scope, type BrowserOptions, type ErrorEvent } from '@sentry/browser'
import { redactPath, scrub, scrubFileName } from './error-scrub'
import type { ErrorTrackingOptions, Reporter } from './error-tracking'

export function sanitizeEvent(event: ErrorEvent): ErrorEvent {
  const route = typeof event.tags?.route === 'string' ? redactPath(event.tags.route) : undefined
  const source = typeof event.tags?.source === 'string' ? event.tags.source : undefined
  return {
    type: undefined,
    event_id: event.event_id,
    timestamp: event.timestamp,
    platform: event.platform,
    level: event.level,
    release: event.release,
    environment: event.environment,
    sdk: event.sdk,
    message: event.message === undefined ? undefined : scrub(event.message),
    transaction: route,
    tags: { ...(source && { source }), ...(route && { route }) },
    exception: event.exception && {
      values: event.exception.values?.map((value) => ({
        type: value.type === undefined ? undefined : scrub(value.type),
        value: value.value === undefined ? undefined : scrub(value.value),
        mechanism: value.mechanism && { type: value.mechanism.type, handled: value.mechanism.handled },
        stacktrace: value.stacktrace && {
          frames: value.stacktrace.frames?.map((frame) => ({
            function: frame.function === undefined ? undefined : scrub(frame.function),
            filename: frame.filename === undefined ? undefined : scrubFileName(frame.filename),
            lineno: frame.lineno,
            colno: frame.colno,
            in_app: frame.in_app,
          })),
        },
      })),
    },
  }
}

export function createReporter(
  options: ErrorTrackingOptions,
  transport: BrowserOptions['transport'] = makeFetchTransport,
): Reporter {
  const client = new BrowserClient({
    dsn: options.dsn,
    environment: options.environment,
    release: options.release,
    integrations: [],
    stackParser: defaultStackParser,
    transport: transport ?? makeFetchTransport,
    // The page address can hold a reset or share token.
    transportOptions: { fetchOptions: { referrerPolicy: 'no-referrer' } },
    sendClientReports: false,
    maxBreadcrumbs: 0,
    dataCollection: { userInfo: false, cookies: false, httpHeaders: false, httpBodies: [], urlQueryParams: false },
    beforeSend: sanitizeEvent,
  })
  const base = new Scope()
  base.setClient(client)
  client.init()
  return {
    capture(error, source, route) {
      const scope = base.clone()
      scope.setTag('source', source)
      scope.setTag('route', redactPath(route))
      scope.captureException(error)
    },
  }
}
