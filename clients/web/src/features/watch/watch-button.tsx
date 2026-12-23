import { useEffect } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import { HeartIcon } from '../../components/icons'
import { ApiError } from '../../lib/api'
import { useAuth } from '../auth/auth-context'
import { useToggleWatch, useWatchedIds } from './api'
import { returnTo } from '../auth/return-to'

const PENDING_KEY = 'productexit.pendingWatch'

/** A heart that adds or removes a listing from the watchlist. Signed-out visitors are sent to sign in first. */
export function WatchButton({ listingId, name, className = '' }: { listingId: string; name: string; className?: string }) {
  const auth = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const watched = useWatchedIds().has(listingId)
  const toggle = useToggleWatch()

  function onClick() {
    if (auth.status !== 'authenticated') {
      try {
        sessionStorage.setItem(PENDING_KEY, listingId)
      } catch {
        // Without storage the visitor just signs in and taps the heart again.
      }
      void navigate('/login', { state: { from: returnTo(location) } })
      return
    }
    toggle.mutate({ listingId, watch: !watched })
  }

  const overLimit = toggle.error instanceof ApiError && toggle.error.code === 'MEMBERSHIP_REQUIRED'

  return (
    <>
      {overLimit && (
        <Dialog title="Your watchlist is full" onClose={() => toggle.reset()}>
          <FormError error={toggle.error} />
        </Dialog>
      )}
    <button
      type="button"
      aria-pressed={watched}
      aria-label={watched ? `Stop watching ${name}` : `Watch ${name}`}
      title={watched ? 'On your watchlist' : 'Add to your watchlist'}
      disabled={toggle.isPending}
      onClick={onClick}
      className={`relative z-10 rounded-full p-1.5 hover:bg-slate-100 disabled:opacity-60 ${watched ? 'text-rose-600' : 'text-slate-500'} ${className}`}
    >
      <HeartIcon filled={watched} className="size-5" />
    </button>
    </>
  )
}

/** After signing in, adds the listing the visitor tried to watch while signed out. */
export function PendingWatchHost() {
  const auth = useAuth()
  const toggle = useToggleWatch()
  const mutate = toggle.mutate
  const authed = auth.status === 'authenticated'
  useEffect(() => {
    if (!authed) return
    let id: string | null = null
    try {
      id = sessionStorage.getItem(PENDING_KEY)
      sessionStorage.removeItem(PENDING_KEY)
    } catch {
      return
    }
    if (id) mutate({ listingId: id, watch: true })
  }, [authed, mutate])
  return null
}
