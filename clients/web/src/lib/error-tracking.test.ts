import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from './api'
import { initErrorTracking, reportError, type Reporter } from './error-tracking'

const options = { dsn: 'https://public@o1.ingest.sentry.io/2', environment: 'test' }

let stop = () => {}
afterEach(() => {
  stop()
  vi.useRealTimers()
})

function setUp() {
  const capture = vi.fn<Reporter['capture']>()
  const load = vi.fn(async () => ({ capture }))
  stop = initErrorTracking(options, load)
  return { capture, load }
}

const flush = () => new Promise((resolve) => setTimeout(resolve, 0))

function rejection(reason: unknown) {
  const event = new Event('unhandledrejection')
  Object.assign(event, { reason })
  window.dispatchEvent(event)
}

describe('error tracking', () => {
  it('stays off without a DSN: nothing is loaded', async () => {
    vi.useFakeTimers()
    const load = vi.fn()
    stop = initErrorTracking({ dsn: '', environment: 'test' }, load)
    reportError(new Error('boom'), 'boundary')
    rejection(new Error('boom'))
    await vi.advanceTimersByTimeAsync(60_000)
    expect(load).not.toHaveBeenCalled()
  })

  it('loads the SDK when the page is idle, once', async () => {
    vi.useFakeTimers()
    const { load } = setUp()
    expect(load).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(5000)
    reportError(new Error('later'), 'boundary')
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('reports unhandled errors, rejections and boundary errors', async () => {
    const { capture } = setUp()
    const thrown = new Error('thrown')
    const rejected = new Error('rejected')
    const rendered = new Error('rendered')
    window.dispatchEvent(new ErrorEvent('error', { error: thrown }))
    rejection(rejected)
    reportError(rendered, 'boundary')
    await flush()
    expect(capture.mock.calls).toEqual([
      [thrown, 'unhandled', '/'],
      [rejected, 'rejection', '/'],
      [rendered, 'boundary', '/'],
    ])
  })

  it('skips refused requests, aborts, repeats and events with no error', async () => {
    const { capture } = setUp()
    rejection(new ApiError(404, 'NOT_FOUND', 'no'))
    rejection(new DOMException('stop', 'AbortError'))
    window.dispatchEvent(new ErrorEvent('error', { message: 'Script error.' }))
    const server = new ApiError(500, 'INTERNAL', 'Something went wrong.')
    rejection(server)
    rejection(server)
    await flush()
    expect(capture.mock.calls).toEqual([[server, 'rejection', '/']])
  })

  it('caps how much one page can send', async () => {
    const { capture } = setUp()
    for (let i = 0; i < 50; i++) reportError(new Error(`n${i}`), 'boundary')
    await flush()
    expect(capture).toHaveBeenCalledTimes(20)
  })

  it('tries again when the SDK fails to load', async () => {
    const capture = vi.fn<Reporter['capture']>()
    const load = vi.fn<() => Promise<Reporter>>().mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ capture })
    stop = initErrorTracking(options, load)
    reportError(new Error('first'), 'boundary')
    await flush()
    reportError(new Error('second'), 'boundary')
    await flush()
    expect(load).toHaveBeenCalledTimes(2)
    expect(capture).toHaveBeenCalledTimes(1)
  })
})
