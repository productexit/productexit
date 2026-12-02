import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { useAuth } from '../auth/auth-context'
import { ApiError } from '../../lib/api'
import { useAcceptTeamInvite } from './api'

const teamTokenKey = 'productexit.teamInviteToken'

function readStoredToken(): string {
  try {
    return sessionStorage.getItem(teamTokenKey) ?? ''
  } catch {
    return ''
  }
}

function storeToken(token: string): void {
  try {
    sessionStorage.setItem(teamTokenKey, token)
  } catch {
    // Private mode: the copy kept in state still works for this visit.
  }
}

function clearStoredToken(): void {
  try {
    sessionStorage.removeItem(teamTokenKey)
  } catch {
    // Storage is blocked. Nothing to remove.
  }
}

/**
 * Where a team invitation link lands. The token is kept for this tab and taken
 * out of the address bar, so signing in in between still comes back to it.
 */
export function TeamJoin() {
  const [params] = useSearchParams()
  const [token] = useState(() => {
    const fromUrl = params.get('token') ?? ''
    if (fromUrl) {
      storeToken(fromUrl)
      return fromUrl
    }
    return readStoredToken()
  })
  const auth = useAuth()
  const accept = useAcceptTeamInvite()
  const navigate = useNavigate()
  const started = useRef(false)

  useEffect(() => {
    window.history.replaceState(window.history.state, '', window.location.pathname)
  }, [])

  const code = accept.error instanceof ApiError ? accept.error.code : ''
  const invalid = !token || code === 'TEAM_INVITE_INVALID'

  function onAccept() {
    if (started.current) return
    started.current = true
    accept.mutate(token, {
      onSuccess: () => {
        clearStoredToken()
        void navigate('/account/team', { replace: true })
      },
      onError: (error) => {
        started.current = false
        if (error instanceof ApiError && error.code === 'TEAM_INVITE_INVALID') clearStoredToken()
      },
    })
  }

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Join a Pro team</h1>
      {invalid ? (
        <p role="alert" className="mt-6 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
          This invitation is invalid, already used or expired. Ask for a new one.
        </p>
      ) : auth.status === 'authenticated' ? (
        <div className="mt-6 space-y-3">
          <p className="text-sm text-slate-600">
            Joining shares the team's Pro buyer benefits with you. Your offers, NDAs, watchlist and saved searches stay
            your own, and you won't see the team's billing.
          </p>
          {accept.error && (
            <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
              {accept.error.message}
            </p>
          )}
          <button
            type="button"
            onClick={onAccept}
            disabled={accept.isPending}
            className="rounded-md bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800 disabled:opacity-60"
          >
            {accept.isPending ? 'Joining…' : 'Accept invitation'}
          </button>
        </div>
      ) : auth.status === 'anonymous' ? (
        <div className="mt-6 space-y-3">
          <p className="text-sm text-slate-600">
            Sign in, or create an account, with the email address the invitation was sent to.
          </p>
          <Link to="/login" state={{ from: '/team/join' }} className="font-semibold text-brand-700">
            Sign in to accept
          </Link>
        </div>
      ) : (
        <p className="mt-6 text-slate-500 animate-loading">Loading…</p>
      )}
    </div>
  )
}
