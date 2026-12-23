import { useAuth } from './auth-context'

/** Support staff read the queues; only admins decide. The server checks this too. */
export function useIsAdmin(): boolean {
  const auth = useAuth()
  return auth.status === 'authenticated' && auth.user.platformRole === 'admin'
}
