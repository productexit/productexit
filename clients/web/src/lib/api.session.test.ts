import { delay, http, HttpResponse } from 'msw'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { z } from './zod-config'
import { testSession } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import type { Session } from './schemas'

/** Each tab is its own copy of the module, sharing localStorage and BroadcastChannel. */
async function openTab() {
  vi.resetModules()
  const api = await import('./api')
  const seen: (Session | null)[] = []
  api.onSessionChange((session) => seen.push(session))
  return { ...api, seen }
}

/** A minimal exclusive-only Web Locks implementation; jsdom has none. */
function installLocks() {
  const tails = new Map<string, Promise<unknown>>()
  const request = (name: string, task: () => Promise<unknown>) => {
    const result = (tails.get(name) ?? Promise.resolve()).then(task)
    tails.set(
      name,
      result.catch(() => {}),
    )
    return result
  }
  Object.defineProperty(navigator, 'locks', { configurable: true, value: { request } })
}

const signedInUser = testSession.user as Session['user']
let issued = 0
function session(name = 'session', user = signedInUser): Session {
  issued += 1
  return {
    user,
    accessToken: `${name}-${issued}`,
    accessTokenExpiresAt: new Date(Date.now() + 900_000 + issued * 1000).toISOString(),
  }
}
const otherUser = { ...signedInUser, id: '9b2f6c1e-1111-4222-8333-444455556666', email: 'other@example.com' }
const unauthorized = () =>
  HttpResponse.json({ error: { code: 'UNAUTHORIZED', message: 'Session expired.' } }, { status: 401 })

/** Lets broadcast messages arrive. */
const settle = () => new Promise((resolve) => setTimeout(resolve, 50))

/** Counts refreshes and how many ran at once. */
function countRefreshes(answer: () => Response = () => HttpResponse.json(session())) {
  const stats = { calls: 0, active: 0, peak: 0 }
  server.use(
    http.post('*/api/v1/auth/refresh', async () => {
      stats.calls += 1
      stats.active += 1
      stats.peak = Math.max(stats.peak, stats.active)
      await delay(20)
      stats.active -= 1
      return answer()
    }),
  )
  return stats
}

beforeEach(() => {
  localStorage.clear()
  installLocks()
})
afterEach(() => {
  Reflect.deleteProperty(navigator, 'locks')
})

describe('refresh across tabs', () => {
  it('takes turns, so two tabs never send the cookie at the same moment', async () => {
    const a = await openTab()
    const b = await openTab()
    const stats = countRefreshes()
    const [first, second] = await Promise.all([a.refreshSession(), b.refreshSession()])
    expect(stats.peak).toBe(1)
    expect(first).not.toBeNull()
    expect(second).not.toBeNull()
  })

  it('shares one request between callers in a tab', async () => {
    const a = await openTab()
    const stats = countRefreshes()
    await Promise.all([a.refreshSession(), a.refreshSession()])
    expect(stats.calls).toBe(1)
  })

  it('uses the result another tab shared while this one waited', async () => {
    const a = await openTab()
    const b = await openTab()
    const stats = countRefreshes()
    // Hold the lock back until the first tab's broadcast has arrived.
    const original = navigator.locks.request.bind(navigator.locks) as (n: string, t: () => Promise<unknown>) => Promise<unknown>
    let turn = 0
    Object.defineProperty(navigator, 'locks', {
      configurable: true,
      value: {
        request: (name: string, task: () => Promise<unknown>) => {
          const mine = ++turn
          return original(name, async () => {
            if (mine === 2) await settle()
            return task()
          })
        },
      },
    })
    const [first, second] = await Promise.all([a.refreshSession(), b.refreshSession()])
    expect(stats.calls).toBe(1)
    expect(second?.accessToken).toBe(first?.accessToken)
  })

  it('still refreshes where Web Locks are unavailable', async () => {
    Reflect.deleteProperty(navigator, 'locks')
    const a = await openTab()
    countRefreshes()
    expect(await a.refreshSession()).not.toBeNull()
  })

  it('tries once more when the response is lost', async () => {
    const a = await openTab()
    let calls = 0
    server.use(
      http.post('*/api/v1/auth/refresh', () => {
        calls += 1
        return calls === 1 ? HttpResponse.error() : HttpResponse.json(session())
      }),
    )
    expect(await a.refreshSession()).not.toBeNull()
    expect(calls).toBe(2)
  })

  it('does not retry a refused session', async () => {
    const a = await openTab()
    const stats = countRefreshes(unauthorized)
    expect(await a.refreshSession()).toBeNull()
    expect(stats.calls).toBe(1)
  })
})

describe('sign-in and sign-out across tabs', () => {
  it('signs the other tabs out', async () => {
    const a = await openTab()
    const b = await openTab()
    const start = session()
    a.startSession(start)
    await settle()
    expect(b.seen.at(-1)?.accessToken).toBe(start.accessToken)

    a.endSession()
    await settle()
    expect(b.seen.at(-1)).toBeNull()
  })

  it('moves the other tabs to a newly signed-in account', async () => {
    const a = await openTab()
    const b = await openTab()
    a.startSession(session())
    await settle()
    a.startSession(session('switched', otherUser))
    await settle()
    expect(b.seen.at(-1)?.user.id).toBe(otherUser.id)
  })

  it('never signs a tab in from a refresh broadcast', async () => {
    const a = await openTab()
    const b = await openTab()
    countRefreshes()
    await a.refreshSession()
    await settle()
    expect(b.seen).toEqual([])
  })

  it('ignores messages from before the latest sign-out', async () => {
    const a = await openTab()
    const old = session()
    a.startSession(old)
    a.endSession()
    const epoch = Number(localStorage.getItem('pe-auth-epoch'))
    const stale = new BroadcastChannel('pe-auth')
    stale.postMessage({ type: 'signed-in', epoch: epoch - 1, session: old })
    stale.postMessage({ type: 'refreshed', epoch: epoch - 1, session: old })
    await settle()
    stale.close()
    expect(a.seen).toEqual([])
  })

  it('discards a refresh that was in flight when another tab signed out', async () => {
    // Without locks nothing stops the two overlapping.
    Reflect.deleteProperty(navigator, 'locks')
    const a = await openTab()
    const b = await openTab()
    b.startSession(session())
    await settle()
    countRefreshes()
    const pending = a.refreshSession()
    b.endSession()
    expect(await pending).toBeNull()
    await settle()
    expect(a.seen.at(-1)).toBeNull()
    expect(b.seen).toEqual([])
  })

  it('waits for a refresh in flight before logging out', async () => {
    const a = await openTab()
    const b = await openTab()
    const order: string[] = []
    server.use(
      http.post('*/api/v1/auth/refresh', async () => {
        await delay(40)
        order.push('refresh')
        return HttpResponse.json(session())
      }),
      http.post('*/api/v1/auth/logout', () => {
        order.push('logout')
        return new HttpResponse(null, { status: 204 })
      }),
    )
    await Promise.all([a.refreshSession(), b.apiFetch('/api/v1/auth/logout', z.undefined(), { method: 'POST' })])
    expect(order).toEqual(['refresh', 'logout'])
  })
})

describe('requests after a 401', () => {
  it('retries with a token another tab already supplied, without refreshing', async () => {
    const a = await openTab()
    const b = await openTab()
    const old = session('old')
    a.startSession(old)
    await settle()
    const stats = countRefreshes()
    const next = session('next')
    server.use(
      http.get('*/api/v1/things', async ({ request }) => {
        if (request.headers.get('Authorization') === `Bearer ${next.accessToken}`) return HttpResponse.json({ ok: true })
        a.startSession(next)
        await settle()
        return unauthorized()
      }),
    )
    await b.apiFetch('/api/v1/things', z.object({ ok: z.boolean() }))
    expect(stats.calls).toBe(0)
  })

  it('does not resend a request as a different account', async () => {
    const a = await openTab()
    a.startSession(session())
    countRefreshes(() => HttpResponse.json(session('switched', otherUser)))
    let sent = 0
    server.use(
      http.post('*/api/v1/things', () => {
        sent += 1
        return unauthorized()
      }),
    )
    await expect(a.apiFetch('/api/v1/things', z.undefined(), { method: 'POST' })).rejects.toMatchObject({ status: 401 })
    expect(sent).toBe(1)
    expect(a.seen.at(-1)?.user.id).toBe(otherUser.id)
  })

  it('refreshes and retries a password change without deadlocking on the lock', async () => {
    const a = await openTab()
    a.startSession(session())
    const stats = countRefreshes()
    let sent = 0
    server.use(
      http.post('*/api/v1/auth/password', () => {
        sent += 1
        return sent === 1 ? unauthorized() : new HttpResponse(null, { status: 204 })
      }),
    )
    await a.apiFetch('/api/v1/auth/password', z.undefined(), { method: 'POST' })
    expect(stats.calls).toBe(1)
    expect(sent).toBe(2)
  })
})

describe('when a refresh fails for a passing reason', () => {
  const badGateway = () => new HttpResponse('<html>502 Bad Gateway</html>', { status: 502 })
  const rateLimited = () =>
    HttpResponse.json(
      { error: { code: 'RATE_LIMITED', message: 'Too many requests.' } },
      { status: 429, headers: { 'Retry-After': '2' } },
    )
  const ok = z.object({ ok: z.boolean() })

  /** /things wants a token newer than the one given. */
  function expire(token: string) {
    server.use(
      http.get('*/api/v1/things', ({ request }) =>
        request.headers.get('Authorization') === `Bearer ${token}` ? unauthorized() : HttpResponse.json({ ok: true }),
      ),
    )
  }

  async function expiredTabs() {
    const a = await openTab()
    const b = await openTab()
    const start = session('expired')
    a.startSession(start)
    await settle()
    b.seen.length = 0
    expire(start.accessToken)
    return { a, b }
  }

  it('keeps the session through a 502, tells no one, and refreshes on the next request', async () => {
    const { a, b } = await expiredTabs()
    const failing = countRefreshes(badGateway)
    const error = await a.apiFetch('/api/v1/things', ok).catch((e: unknown) => e)
    expect(error).toBeInstanceOf(a.ApiError)
    expect(error).toMatchObject({ status: 502 })
    expect(failing.calls).toBe(2)
    await settle()
    expect(a.seen).toEqual([])
    expect(b.seen).toEqual([])

    const working = countRefreshes()
    await expect(a.apiFetch('/api/v1/things', ok)).resolves.toEqual({ ok: true })
    expect(working.calls).toBe(1)
  })

  it('keeps the session through a 429 and leaves the API alone until Retry-After has passed', async () => {
    const { a, b } = await expiredTabs()
    const told: number[] = []
    a.onRateLimited((e) => told.push(e.retryAfter ?? 0))
    const limited = countRefreshes(rateLimited)
    await expect(a.apiFetch('/api/v1/things', ok)).rejects.toMatchObject({
      status: 429,
      code: 'RATE_LIMITED',
      retryAfter: 2,
    })
    await expect(a.apiFetch('/api/v1/things', ok)).rejects.toMatchObject({ status: 429, code: 'RATE_LIMITED' })
    expect(limited.calls).toBe(1)
    expect(told).toHaveLength(2)
    await settle()
    expect(a.seen).toEqual([])
    expect(b.seen).toEqual([])

    const working = countRefreshes()
    await new Promise((resolve) => setTimeout(resolve, 2000))
    await expect(a.apiFetch('/api/v1/things', ok)).resolves.toEqual({ ok: true })
    expect(working.calls).toBe(1)
  })

  it('reports a lost connection as a retryable error, not a sign-out', async () => {
    const { a } = await expiredTabs()
    countRefreshes(() => HttpResponse.error())
    await expect(a.apiFetch('/api/v1/things', ok)).rejects.toMatchObject({ status: 503, code: 'SESSION_REFRESH_FAILED' })
    expect(a.seen).toEqual([])
  })

  it.each([
    ['a page that is not JSON', () => new HttpResponse('<html>maintenance</html>', { status: 200 })],
    ['JSON of another shape', () => HttpResponse.json({ status: 'ok' })],
  ])('treats a 200 holding %s as a failure, not a sign-out', async (_, answer) => {
    const { a } = await expiredTabs()
    countRefreshes(answer)
    await expect(a.apiFetch('/api/v1/things', ok)).rejects.toMatchObject({ status: 502, code: 'SESSION_REFRESH_FAILED' })
    await settle()
    expect(a.seen).toEqual([])
  })

  it.each([401, 403])('still ends the session on %i', async (status) => {
    const { a } = await expiredTabs()
    const stats = countRefreshes(() =>
      HttpResponse.json({ error: { code: 'REFUSED', message: 'No.' } }, { status }),
    )
    await expect(a.apiFetch('/api/v1/things', ok)).rejects.toMatchObject({ status: 401 })
    expect(a.seen).toEqual([null])
    expect(stats.calls).toBe(1)
  })

  it('ignores a failure that arrives after another tab signed out', async () => {
    Reflect.deleteProperty(navigator, 'locks')
    const { a, b } = await expiredTabs()
    countRefreshes(rateLimited)
    const pending = a.refreshSession()
    b.endSession()
    expect(await pending).toBeNull()
  })
})
