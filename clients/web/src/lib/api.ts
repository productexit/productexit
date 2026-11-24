import type { z } from 'zod'
import { apiErrorSchema, sessionSchema, type Session } from './schemas'

/** Base URL for the API. Empty means same-origin (dev proxy / nginx). */
export function apiBaseUrl(): string {
  return (import.meta.env.VITE_API_URL ?? '').replace(/\/$/, '')
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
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

function emitSession(session: Session | null): void {
  for (const listener of sessionListeners) listener(session)
}

async function toApiError(res: Response): Promise<ApiError> {
  const body: unknown = await res.json().catch(() => null)
  const parsed = apiErrorSchema.safeParse(body)
  if (parsed.success) {
    return new ApiError(res.status, parsed.data.error.code, parsed.data.error.message)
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
async function authedFetch(path: string, options: ApiFetchOptions): Promise<Response> {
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

/** Fetch a file. For endpoints that need the access token, so a plain <img src> can't load them. */
export async function apiFetchBlob(path: string, options: ApiFetchOptions = {}): Promise<Blob> {
  return (await authedFetch(path, options)).blob()
}
