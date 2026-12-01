import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { endSession, onSessionChange, refreshSession, startSession } from '../../lib/api'
import type { Session } from '../../lib/schemas'
import { logoutRequest } from './api'
import { AuthContext, type AuthContextValue, type AuthState } from './auth-context'

function stateFor(session: Session | null): AuthState {
  return session ? { status: 'authenticated', user: session.user } : { status: 'anonymous', user: null }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const [state, setState] = useState<AuthState>({ status: 'loading', user: null })

  // Whose session is on screen. undefined until the first answer.
  const shownUserId = useRef<string | null | undefined>(undefined)

  const show = useCallback((session: Session | null) => {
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
    const unsubscribe = onSessionChange((session) => {
      const previous = shownUserId.current
      show(session)
      const next = session?.user.id ?? null
      if (previous === undefined || previous === next) return
      // The account changed underneath this tab: drop what was loaded for the old one.
      if (next === null) queryClient.clear()
      else if (previous !== null) void queryClient.resetQueries()
      else void queryClient.invalidateQueries()
    })
    void refreshSession()
      .catch(() => null)
      .then((session) => {
        if (!cancelled) show(session)
      })
    return () => {
      cancelled = true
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

  const value = useMemo<AuthContextValue>(
    () => ({ ...state, setSession, setUser, logout }),
    [state, setSession, setUser, logout],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
