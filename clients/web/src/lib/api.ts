import { z } from './zod-config'
import { apiErrorSchema, sessionSchema, type Session } from './schemas'

/** Base URL for the API. Empty means same-origin (dev proxy / nginx). */
export function apiBaseUrl(): string {
  return (import.meta.env.VITE_API_URL ?? '').replace(/\/$/, '')
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  /** Seconds to wait before retrying, from the Retry-After header. */
  readonly retryAfter?: number
  /** Requirement codes on BUYER_REQUIREMENTS_NOT_MET: identity, proof_of_funds. */
  readonly missing?: string[]

  constructor(status: number, code: string, message: string, retryAfter?: number, missing?: string[]) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.retryAfter = retryAfter
    this.missing = missing
  }
}

/**
 * The server says this no longer exists for this person. Anything else (a lost
 * connection, a busy server) says nothing about what is already on screen.
 */
export function isGone(error: unknown): boolean {
  return error instanceof ApiError && (error.status === 403 || error.status === 404)
}

// The access token lives only in memory; the refresh token is an httpOnly cookie.
let accessToken: string | null = null
let currentSession: Session | null = null
let refreshInFlight: Promise<Session | null> | null = null
/** The API asked for a pause (Retry-After): refreshes fail with this error until then. */
let refreshPause: { until: number; error: ApiError } | null = null
const sessionListeners = new Set<(session: Session | null) => void>()

// Every tab shares the one refresh cookie, which changes on each refresh. Tabs
// take turns writing it (a Web Lock) and tell each other the outcome (a
// BroadcastChannel). Where locks don't exist, the server's short reuse window
// for a just-rotated token covers concurrent refreshes.
const AUTH_LOCK = 'pe-refresh'
const AUTH_CHANNEL = 'pe-auth'
const AUTH_EPOCH_KEY = 'pe-auth-epoch'
// A stuck request must not hold the lock for every tab. The refresh timeout also
// leaves room for one retry inside the server's 30 second reuse window.
const REFRESH_TIMEOUT_MS = 10_000
const REFRESH_RETRY_DELAY_MS = 500
const COOKIE_WRITE_TIMEOUT_MS = 30_000
/** Longest a Retry-After can keep this tab from refreshing. */
const MAX_REFRESH_PAUSE_MS = 60_000

/** Under /auth so that the browser sends the refresh cookie, which says which session to keep. */
export const PASSWORD_PATH = '/api/v1/auth/password'

/** Requests besides refresh that read or replace the refresh cookie. */
const cookiePaths = new Set([
  '/api/v1/auth/login',
  '/api/v1/auth/login/mfa',
  '/api/v1/auth/signup',
  '/api/v1/auth/logout',
  PASSWORD_PATH,
])

/**
 * The epoch counts sign-ins and sign-outs across tabs. Anything that began in an
 * earlier epoch (a message, a refresh response) is stale and ignored, so it
 * can't sign a logged-out tab back in. Only the number is kept in localStorage.
 */
let seenEpoch = 0
/** The epoch currentSession belongs to. */
let sessionEpoch = 0

function currentEpoch(): number {
  let stored = 0
  try {
    stored = Number(localStorage.getItem(AUTH_EPOCH_KEY)) || 0
  } catch {
    // Storage is blocked: rely on the epochs carried by messages.
  }
  seenEpoch = Math.max(seenEpoch, stored)
  return seenEpoch
}

function nextEpoch(): number {
  seenEpoch = currentEpoch() + 1
  try {
    localStorage.setItem(AUTH_EPOCH_KEY, String(seenEpoch))
  } catch {
    // Storage is blocked: other tabs learn the epoch from the message.
  }
  return seenEpoch
}

const authMessageSchema = z.discriminatedUnion('type', [
  z.object({ type: z.literal('signed-in'), epoch: z.number(), session: sessionSchema }),
  z.object({ type: z.literal('refreshed'), epoch: z.number(), session: sessionSchema }),
  z.object({ type: z.literal('signed-out'), epoch: z.number() }),
])
type AuthMessage = z.infer<typeof authMessageSchema>

/** The latest refresh another tab shared. seq tells whether it arrived during a wait. */
let shared: { session: Session; epoch: number; seq: number } | null = null
let sharedSeq = 0

const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel(AUTH_CHANNEL)

function broadcast(message: AuthMessage): void {
  channel?.postMessage(message)
}

function adopt(session: Session): void {
  currentSession = session
  accessToken = session.accessToken
  refreshPause = null
  sessionEpoch = currentEpoch()
}

export function setAccessToken(token: string | null): void {
  accessToken = token
  if (!token) {
    currentSession = null
    shared = null
    refreshPause = null
  }
}

/** The person signed in (or switched account) in this tab. Other tabs follow. */
export function startSession(session: Session): void {
  const epoch = nextEpoch()
  shared = null
  adopt(session)
  broadcast({ type: 'signed-in', epoch, session })
}

/** The person signed out, or the account may no longer be used. Other tabs follow. */
export function endSession(): void {
  const epoch = nextEpoch()
  setAccessToken(null)
  broadcast({ type: 'signed-out', epoch })
}

if (channel) {
  channel.onmessage = (event: MessageEvent<unknown>) => {
    const parsed = authMessageSchema.safeParse(event.data)
    if (!parsed.success) return
    const message = parsed.data
    if (message.epoch < currentEpoch()) return
    seenEpoch = message.epoch
    switch (message.type) {
      case 'signed-in':
        shared = null
        adopt(message.session)
        emitSession(message.session)
        break
      case 'signed-out':
        setAccessToken(null)
        emitSession(null)
        break
      case 'refreshed': {
        shared = { session: message.session, epoch: message.epoch, seq: ++sharedSeq }
        // A refresh only updates a tab already signed in to that account. It never signs one in.
        if (
          currentSession?.user.id === message.session.user.id &&
          Date.parse(message.session.accessTokenExpiresAt) >= Date.parse(currentSession.accessTokenExpiresAt)
        ) {
          adopt(message.session)
          emitSession(message.session)
        }
        break
      }
      default: {
        const unknown: never = message
        return unknown
      }
    }
  }
}

/** Notified when the session changes in the background: a refresh, a lost session, or another tab. */
export function onSessionChange(listener: (session: Session | null) => void): () => void {
  sessionListeners.add(listener)
  return () => sessionListeners.delete(listener)
}

const emailNotVerifiedListeners = new Set<() => void>()

/** Called when the API refuses an action because the account's email isn't confirmed. */
export function onEmailNotVerified(listener: () => void): () => void {
  emailNotVerifiedListeners.add(listener)
  return () => emailNotVerifiedListeners.delete(listener)
}

const termsReacceptanceListeners = new Set<() => void>()

/** Called when the API refuses an action until updated legal documents are accepted. */
export function onTermsReacceptance(listener: () => void): () => void {
  termsReacceptanceListeners.add(listener)
  return () => termsReacceptanceListeners.delete(listener)
}

/**
 * Asks the person for a fresh second factor. The host resolves true once it's
 * confirmed, and the refused request is then sent again once.
 */
let stepUpHandler: (() => Promise<boolean>) | null = null

/** Registers the step-up prompt. Pass null to remove it. */
export function setStepUpHandler(handler: (() => Promise<boolean>) | null): void {
  stepUpHandler = handler
}

const rateLimitedListeners = new Set<(error: ApiError) => void>()

/** Called when the API answers 429, so the app can tell the person how long to wait. */
export function onRateLimited(listener: (error: ApiError) => void): () => void {
  rateLimitedListeners.add(listener)
  return () => rateLimitedListeners.delete(listener)
}

function emitRateLimited(error: ApiError): void {
  for (const listener of rateLimitedListeners) listener(error)
}

function emitSession(session: Session | null): void {
  for (const listener of sessionListeners) listener(session)
}

async function toApiError(res: Response): Promise<ApiError> {
  const body: unknown = await res.json().catch(() => null)
  const parsed = apiErrorSchema.safeParse(body)
  const wait = Number(res.headers.get('Retry-After'))
  const retryAfter = Number.isFinite(wait) && wait > 0 ? wait : undefined
  if (parsed.success) {
    return new ApiError(
      res.status,
      parsed.data.error.code,
      parsed.data.error.message,
      retryAfter,
      parsed.data.error.missing,
    )
  }
  return new ApiError(res.status, 'UNKNOWN', `Request failed with status ${res.status}.`, retryAfter)
}

/** Runs task while no other tab is writing the refresh cookie, where the browser can tell. */
async function withAuthLock<T>(task: () => Promise<T>): Promise<T> {
  // Older browsers and insecure origins have no Web Locks.
  const locks = (navigator as { locks?: LockManager }).locks
  if (!locks) return task()
  let started = false
  try {
    return (await locks.request(AUTH_LOCK, () => {
      started = true
      return task()
    })) as T
  } catch (error) {
    if (started) throw error
    // The lock itself was refused (a sandboxed frame, for example).
    return task()
  }
}

async function fetchWithTimeout(url: string, init: RequestInit, timeoutMs: number): Promise<Response> {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), timeoutMs)
  try {
    return await fetch(url, { signal: controller.signal, ...init })
  } finally {
    clearTimeout(timer)
  }
}

/**
 * Calls the refresh endpoint, trying once more after a network or server error.
 * The server may have rotated the token before the response was lost; it accepts
 * the same cookie again for a short while.
 */
async function postRefresh(): Promise<Response> {
  const send = () =>
    fetchWithTimeout(
      `${apiBaseUrl()}/api/v1/auth/refresh`,
      { method: 'POST', credentials: 'include' },
      REFRESH_TIMEOUT_MS,
    )
  try {
    const res = await send()
    if (res.status < 500) return res
  } catch {
    // Retried below; a second failure reaches the caller.
  }
  await new Promise((resolve) => setTimeout(resolve, REFRESH_RETRY_DELAY_MS))
  return send()
}

/**
 * The new session, or null when the API says there is none. Only a 401 or 403
 * says that (the server drops the cookie on no other answer). Anything else is a
 * passing failure and throws a retryable ApiError: the cookie is still good.
 */
async function requestSession(): Promise<Session | null> {
  let res: Response
  try {
    res = await postRefresh()
  } catch {
    throw new ApiError(
      503,
      'SESSION_REFRESH_FAILED',
      'We couldn’t reach Product Exit. Check your connection and try again.',
    )
  }
  if (res.status === 401 || res.status === 403) return null
  if (!res.ok) throw await toApiError(res)
  const parsed = sessionSchema.safeParse(await res.json().catch(() => null))
  if (!parsed.success) {
    throw new ApiError(502, 'SESSION_REFRESH_FAILED', 'Product Exit sent an answer we couldn’t read. Try again in a moment.')
  }
  return parsed.data
}

/** Holds the lock. seqAtStart is sharedSeq from before this tab started waiting. */
async function exchangeCookie(seqAtStart: number): Promise<Session | null> {
  const epoch = currentEpoch()
  // Another tab refreshed while this one waited: use its result.
  if (
    shared &&
    shared.seq > seqAtStart &&
    shared.epoch === epoch &&
    (!currentSession || currentSession.user.id === shared.session.user.id)
  ) {
    adopt(shared.session)
    return shared.session
  }
  let session: Session | null = null
  let failure: unknown = null
  try {
    session = await requestSession()
  } catch (error) {
    failure = error
  }
  // Someone signed in or out while the request was in flight: its answer is stale.
  if (currentEpoch() !== epoch) return sessionEpoch === currentEpoch() ? currentSession : null
  if (failure) {
    if (failure instanceof ApiError && failure.retryAfter) {
      refreshPause = {
        until: Date.now() + Math.min(failure.retryAfter * 1000, MAX_REFRESH_PAUSE_MS),
        error: failure,
      }
    }
    throw failure
  }
  if (!session) {
    setAccessToken(null)
    return null
  }
  adopt(session)
  broadcast({ type: 'refreshed', epoch, session })
  return session
}

/**
 * Exchange the refresh cookie for a new session. Concurrent calls share one
 * request, and tabs take turns. Resolves null when there is no session. Throws
 * an ApiError when the API couldn't answer: the person is still signed in, so
 * keep what they have and try again later.
 */
export function refreshSession(): Promise<Session | null> {
  if (refreshPause) {
    const { until, error } = refreshPause
    const seconds = Math.ceil((until - Date.now()) / 1000)
    if (seconds > 0) return Promise.reject(new ApiError(error.status, error.code, error.message, seconds))
    refreshPause = null
  }
  if (!refreshInFlight) {
    const seqAtStart = sharedSeq
    refreshInFlight = withAuthLock(() => exchangeCookie(seqAtStart)).finally(() => {
      refreshInFlight = null
    })
  }
  return refreshInFlight
}

type ApiFetchOptions = Omit<RequestInit, 'body'> & {
  body?: unknown
  /** Multipart body. The browser sets Content-Type, including the boundary. */
  form?: FormData
}

/** Send an authenticated request, refreshing the session once on 401. Throws ApiError on failure. */
async function authedFetch(path: string, options: ApiFetchOptions, allowStepUp = true): Promise<Response> {
  const { body, form, headers: headerInit, ...rest } = options
  // The token on the latest attempt, and whose it was.
  let sentToken: string | null = null
  let sentUserId: string | undefined
  const send = () => {
    sentToken = accessToken
    sentUserId = currentSession?.user.id
    const headers = new Headers(headerInit)
    let payload: BodyInit | undefined
    if (form) {
      payload = form
    } else if (body !== undefined) {
      headers.set('Content-Type', 'application/json')
      payload = JSON.stringify(body)
    }
    if (accessToken) headers.set('Authorization', `Bearer ${accessToken}`)
    const url = `${apiBaseUrl()}${path}`
    const init: RequestInit = { ...rest, headers, credentials: 'include', body: payload }
    return cookiePaths.has(path)
      ? fetchWithTimeout(url, init, COOKIE_WRITE_TIMEOUT_MS)
      : fetch(url, init)
  }
  // Only the request itself holds the lock: a refresh after a 401 takes it again.
  const attempt = () => (cookiePaths.has(path) ? withAuthLock(send) : send())

  let res = await attempt()
  if (res.status === 401 && sentToken && accessToken && (path === PASSWORD_PATH || !path.startsWith('/api/v1/auth/'))) {
    const userId = sentUserId
    let session: Session | null
    if (currentSession && accessToken !== sentToken) {
      // Another tab already supplied a newer token.
      session = currentSession
    } else {
      try {
        session = await refreshSession()
      } catch (error) {
        // Not a sign-out: this request fails and a later one refreshes again.
        if (error instanceof ApiError && error.code === 'RATE_LIMITED') emitRateLimited(error)
        throw error
      }
      emitSession(session)
    }
    // Never resend a request as a different account from the one that made it.
    if (session && (userId === undefined || session.user.id === userId)) res = await attempt()
  }

  if (!res.ok) {
    const error = await toApiError(res)
    // An admin suspended this account mid-session: drop the session so the app returns to sign-in.
    // A late answer about a token this tab no longer uses is ignored.
    if (error.code === 'ACCOUNT_SUSPENDED' && accessToken && sentToken === accessToken) {
      endSession()
      emitSession(null)
    }
    // The gated button explains itself instead of failing silently.
    if (error.code === 'EMAIL_NOT_VERIFIED') {
      for (const listener of emailNotVerifiedListeners) listener()
    }
    if (error.code === 'TERMS_REACCEPTANCE_REQUIRED') {
      for (const listener of termsReacceptanceListeners) listener()
    }
    if (error.code === 'RATE_LIMITED') emitRateLimited(error)
    // Two-factor is on and this action needs a fresh code: ask once, then retry.
    if (error.code === 'MFA_STEP_UP_REQUIRED' && allowStepUp && stepUpHandler) {
      if (await stepUpHandler()) return authedFetch(path, options, false)
    }
    throw error
  }
  return res
}

/**
 * Fetch JSON from the API and validate it with `schema`. Adds the access token,
 * retries once after refreshing on 401, and throws ApiError on failure.
 */
export async function apiFetch<T extends z.ZodType>(
  path: string,
  schema: T,
  options: ApiFetchOptions = {},
): Promise<z.infer<T>> {
  const res = await authedFetch(path, options)
  if (res.status === 204) return schema.parse(undefined)
  return schema.parse(await res.json())
}

/**
 * The raw response, for endpoints that answer with either JSON or a file
 * depending on state (a data export is JSON while it builds). Throws ApiError on failure.
 */
export function apiFetchRaw(path: string, options: ApiFetchOptions = {}): Promise<Response> {
  return authedFetch(path, options)
}

/** Fetch a file. For endpoints that need the access token, so a plain <img src> can't load them. */
export async function apiFetchBlob(path: string, options: ApiFetchOptions = {}): Promise<Blob> {
  return (await authedFetch(path, options)).blob()
}
