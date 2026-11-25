import type { z } from 'zod'
import { apiErrorSchema, sessionSchema, type Session } from './schemas'

/** Base URL for the API. Empty means same-origin (dev proxy / nginx). */
export function apiBaseUrl(): string {
  return (import.meta.env.VITE_API_URL ?? '').replace(/\/$/, '')
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  /** Seconds to wait before retrying, from the Retry-After header of a 429. */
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

// The access token lives only in memory; the refresh token is an httpOnly cookie.
let accessToken: string | null = null
let refreshInFlight: Promise<Session | null> | null = null
const sessionListeners = new Set<(session: Session | null) => void>()

export function setAccessToken(token: string | null): void {
  accessToken = token
}

/** Notified when a background refresh succeeds or the session is lost. */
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

function emitSession(session: Session | null): void {
  for (const listener of sessionListeners) listener(session)
}

async function toApiError(res: Response): Promise<ApiError> {
  const body: unknown = await res.json().catch(() => null)
  const parsed = apiErrorSchema.safeParse(body)
  if (parsed.success) {
    const wait = Number(res.headers.get('Retry-After'))
    return new ApiError(
      res.status,
      parsed.data.error.code,
      parsed.data.error.message,
      Number.isFinite(wait) && wait > 0 ? wait : undefined,
      parsed.data.error.missing,
    )
  }
  return new ApiError(res.status, 'UNKNOWN', `Request failed with status ${res.status}.`)
}

/** Exchange the refresh cookie for a new session. Concurrent calls share one request. */
export function refreshSession(): Promise<Session | null> {
  refreshInFlight ??= (async () => {
    try {
      const res = await fetch(`${apiBaseUrl()}/api/v1/auth/refresh`, {
        method: 'POST',
        credentials: 'include',
      })
      if (!res.ok) {
        setAccessToken(null)
        return null
      }
      const session = sessionSchema.parse(await res.json())
      setAccessToken(session.accessToken)
      return session
    } finally {
      refreshInFlight = null
    }
  })()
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
  const send = () => {
    const headers = new Headers(headerInit)
    let payload: BodyInit | undefined
    if (form) {
      payload = form
    } else if (body !== undefined) {
      headers.set('Content-Type', 'application/json')
      payload = JSON.stringify(body)
    }
    if (accessToken) headers.set('Authorization', `Bearer ${accessToken}`)
    return fetch(`${apiBaseUrl()}${path}`, {
      ...rest,
      headers,
      credentials: 'include',
      body: payload,
    })
  }

  let res = await send()
  if (res.status === 401 && accessToken && !path.startsWith('/api/v1/auth/')) {
    const session = await refreshSession()
    emitSession(session)
    if (session) res = await send()
  }

  if (!res.ok) {
    const error = await toApiError(res)
    // An admin suspended this account mid-session: drop the session so the app returns to sign-in.
    if (error.code === 'ACCOUNT_SUSPENDED' && accessToken) {
      setAccessToken(null)
      emitSession(null)
    }
    // The gated button explains itself instead of failing silently.
    if (error.code === 'EMAIL_NOT_VERIFIED') {
      for (const listener of emailNotVerifiedListeners) listener()
    }
    if (error.code === 'TERMS_REACCEPTANCE_REQUIRED') {
      for (const listener of termsReacceptanceListeners) listener()
    }
    if (error.code === 'RATE_LIMITED') {
      for (const listener of rateLimitedListeners) listener(error)
    }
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
