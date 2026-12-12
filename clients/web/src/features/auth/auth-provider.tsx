import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { ApiError, endSession, onSessionChange, refreshSession, startSession } from '../../lib/api'
import type { Session } from '../../lib/schemas'
import { logoutRequest } from './api'
import { AuthContext, type AuthContextValue, type AuthState } from './auth-context'

/** Pause before each background retry of the session check; the last one repeats. */
const RETRY_DELAYS_MS = [1000, 2000, 5000, 10_000, 20_000, 30_000]
/** A longer Retry-After doesn't keep the page waiting beyond this. */
const MAX_RETRY_AFTER_MS = 60_000

function stateFor(session: Session | null): AuthState {
  return session ? { status: 'authenticated', user: session.user } : { status: 'anonymous', user: null }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const [state, setState] = useState<AuthState>({ status: 'loading', user: null })

  // Whose session is on screen. undefined until the first answer.
  const shownUserId = useRef<string | null | undefined>(undefined)
  // Whether the session check still has to get an answer.
  const checking = useRef(true)
  const check = useRef<() => Promise<void>>(() => Promise.resolve())

  const show = useCallback((session: Session | null) => {
    checking.current = false
    shownUserId.current = session?.user.id ?? null
    setState(stateFor(session))
  }, [])

  // An explicit sign-in or sign-out in this tab, which other tabs follow.
  const setSession = useCallback(
    (session: Session | null) => {
      if (session) startSession(session)
      else endSession()
      show(session)
    },
    [show],
  )

  const setUser = useCallback((user: Session['user']) => {
    setState((current) => (current.status === 'authenticated' ? { status: 'authenticated', user } : current))
  }, [])

  // Restore the session from the refresh cookie on page load.
  useEffect(() => {
    let cancelled = false
    let timer: number | undefined
    let failures = 0
    const change = (session: Session | null) => {
      const previous = shownUserId.current
      show(session)
      const next = session?.user.id ?? null
      if (previous === undefined || previous === next) return
      // The account changed underneath this tab: drop what was loaded for the old one.
      if (next === null) queryClient.clear()
      else if (previous !== null) void queryClient.resetQueries()
      else void queryClient.invalidateQueries()
    }
    const unsubscribe = onSessionChange(change)
    check.current = async () => {
      window.clearTimeout(timer)
      if (!checking.current) return
      try {
        const session = await refreshSession()
        if (!cancelled && checking.current) change(session)
      } catch (error) {
        // A sign-in, here or in another tab, may have answered meanwhile.
        if (cancelled || !checking.current) return
        // The API is down or busy, which says nothing about the session. Public
        // pages carry on as for a visitor; private ones wait (RequireAuth).
        shownUserId.current = null
        setState((current) => (current.status === 'unavailable' ? current : { status: 'unavailable', user: null }))
        const delay = RETRY_DELAYS_MS[Math.min(failures, RETRY_DELAYS_MS.length - 1)]!
        failures += 1
        const asked = error instanceof ApiError ? Math.min((error.retryAfter ?? 0) * 1000, MAX_RETRY_AFTER_MS) : 0
        // Spread out, so every open tab doesn't come back in the same instant.
        window.clearTimeout(timer)
        timer = window.setTimeout(() => void check.current(), Math.max(delay, asked) * (1 + Math.random() / 4))
      }
    }
    void check.current()
    return () => {
      cancelled = true
      window.clearTimeout(timer)
      unsubscribe()
    }
  }, [queryClient, show])

  const logout = useCallback(async () => {
    try {
      await logoutRequest()
    } finally {
      setSession(null)
      queryClient.clear()
    }
  }, [queryClient, setSession])

  const retrySession = useCallback(() => check.current(), [])

  const value = useMemo<AuthContextValue>(
    () => ({ ...state, setSession, setUser, logout, retrySession }),
    [state, setSession, setUser, logout, retrySession],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
