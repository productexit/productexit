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
      http.post('*/api/v1/me/password', () => {
        sent += 1
        return sent === 1 ? unauthorized() : new HttpResponse(null, { status: 204 })
      }),
    )
    await a.apiFetch('/api/v1/me/password', z.undefined(), { method: 'POST' })
    expect(stats.calls).toBe(1)
    expect(sent).toBe(2)
  })
})
