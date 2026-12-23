import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'
import { useAuth } from './auth-context'
import { SessionUnavailable } from './session-unavailable'
import { returnTo } from './return-to'

/** Renders children only for signed-in users; otherwise redirects to /login. */
export function RequireAuth({ children }: { children: ReactNode }) {
  const auth = useAuth()
  const location = useLocation()

  switch (auth.status) {
    case 'loading':
      return <p className="p-8 text-slate-500 animate-loading">Loading…</p>
    case 'anonymous':
      return <Navigate to="/login" replace state={{ from: returnTo(location) }} />
    case 'unavailable':
      return <SessionUnavailable />
    case 'authenticated':
      return children
    default: {
      const exhaustive: never = auth
      return exhaustive
    }
  }
}
