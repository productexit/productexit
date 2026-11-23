import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { onSessionChange, refreshSession, setAccessToken } from '../../lib/api'
import type { Session } from '../../lib/schemas'
import { logoutRequest } from './api'
import { AuthContext, type AuthContextValue, type AuthState } from './auth-context'

function stateFor(session: Session | null): AuthState {
  return session ? { status: 'authenticated', user: session.user } : { status: 'anonymous', user: null }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const [state, setState] = useState<AuthState>({ status: 'loading', user: null })

  const setSession = useCallback((session: Session | null) => {
    setAccessToken(session?.accessToken ?? null)
    setState(stateFor(session))
  }, [])

  const setUser = useCallback((user: Session['user']) => {
    setState((current) => (current.status === 'authenticated' ? { status: 'authenticated', user } : current))
  }, [])

  // Restore the session from the refresh cookie on page load.
  useEffect(() => {
    let cancelled = false
    void refreshSession().then((session) => {
      if (!cancelled) setState(stateFor(session))
    })
    const unsubscribe = onSessionChange((session) => setState(stateFor(session)))
    return () => {
      cancelled = true
      unsubscribe()
    }
  }, [])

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
