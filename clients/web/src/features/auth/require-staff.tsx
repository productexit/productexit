import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { useAuth } from './auth-context'

/** Renders children for support staff and admins. Sign-in is handled by RequireAuth. */
export function RequireStaff({ children }: { children: ReactNode }) {
  const auth = useAuth()
  switch (auth.status) {
    case 'loading':
      return <p className="p-8 text-slate-500 animate-loading">Loading…</p>
    case 'anonymous':
    case 'unavailable':
      return null
    case 'authenticated':
      if (auth.user.platformRole === 'user') {
        return (
          <div className="mx-auto max-w-3xl px-6 py-16">
            <h1 className="font-display text-5xl">Admin</h1>
            <p className="mt-4 text-lg text-slate-600">Your account doesn't have the support or admin role.</p>
            <p className="mt-6">
              <Link to="/" className="font-semibold text-brand-600 hover:text-brand-800">Back to the marketplace</Link>
            </p>
          </div>
        )
      }
      return children
    default: {
      const exhaustive: never = auth
      return exhaustive
    }
  }
}
