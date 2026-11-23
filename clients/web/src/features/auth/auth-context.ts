import { createContext, useContext } from 'react'
import type { Session, User } from '../../lib/schemas'

export type AuthState =
  | { status: 'loading'; user: null }
  | { status: 'authenticated'; user: User }
  | { status: 'anonymous'; user: null }

export type AuthContextValue = AuthState & {
  /** Store a session returned by login/signup, or clear it with null. */
  setSession: (session: Session | null) => void
  /** Replace the signed-in user after a profile update. */
  setUser: (user: User) => void
  logout: () => Promise<void>
}

export const AuthContext = createContext<AuthContextValue | null>(null)

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>')
  return ctx
}
