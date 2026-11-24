import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { useAuth } from '../features/auth/auth-context'
import { initials } from '../lib/format'
import { IdentityBadge, VerifiedBadge } from './verified-badge'

/** Avatar button with a small account menu (signed-in users only). */
export function UserMenu({ showName = true }: { showName?: boolean }) {
  const auth = useAuth()
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const close = (e: MouseEvent | KeyboardEvent) => {
      if (e instanceof KeyboardEvent ? e.key === 'Escape' : !ref.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', close)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', close)
    }
  }, [open])

  if (auth.status !== 'authenticated') return null
  const name = auth.user.displayName
  const clear = auth.user.backgroundCheckStatus === 'clear'
  const identityVerified = auth.user.kycStatus === 'verified'

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex cursor-pointer items-center gap-2.5 rounded-lg px-1.5 py-1 hover:bg-slate-100"
      >
        <span className="relative">
          {auth.user.avatarUrl ? (
            <img src={auth.user.avatarUrl} alt="" className="size-9 rounded-full object-cover" />
          ) : (
            <span className="flex size-9 items-center justify-center rounded-full bg-brand-50 text-sm font-semibold text-brand-700" aria-hidden="true">
              {initials(name)}
            </span>
          )}
          {clear && !showName && <VerifiedBadge decorative className="absolute -right-1 -bottom-1 size-4 ring-2 ring-white" />}
        </span>
        <span className={showName ? 'flex items-center gap-1.5 text-[15px] font-medium' : 'sr-only'}>
          {name}
          {identityVerified && showName && <IdentityBadge decorative className="size-4" />}
          {clear && showName && <VerifiedBadge decorative className="size-4" />}
        </span>
      </button>
      {open && (
        <div role="menu" className="absolute right-0 z-30 mt-2 w-48 origin-top-right animate-pop rounded-xl border border-slate-200 bg-white p-1.5 shadow-lg shadow-slate-900/5">
          <Link role="menuitem" to="/profile" onClick={() => setOpen(false)} className="block rounded-lg px-3 py-2 text-sm hover:bg-slate-100">
            Profile
          </Link>
          <Link role="menuitem" to="/studio" onClick={() => setOpen(false)} className="block rounded-lg px-3 py-2 text-sm hover:bg-slate-100">
            Studio
          </Link>
          <Link role="menuitem" to="/messages" onClick={() => setOpen(false)} className="block rounded-lg px-3 py-2 text-sm hover:bg-slate-100">
            Messages
          </Link>
          <Link role="menuitem" to="/deals" onClick={() => setOpen(false)} className="block rounded-lg px-3 py-2 text-sm hover:bg-slate-100">
            My deals
          </Link>
          {auth.user.platformRole === 'admin' && (
            <Link role="menuitem" to="/admin" onClick={() => setOpen(false)} className="block rounded-lg px-3 py-2 text-sm font-semibold hover:bg-slate-100">
              Admin portal
            </Link>
          )}
          <button
            role="menuitem"
            type="button"
            onClick={() => {
              setOpen(false)
              void auth.logout()
            }}
            className="block w-full cursor-pointer rounded-lg px-3 py-2 text-left text-sm hover:bg-slate-100 active:scale-100"
          >
            Log out
          </button>
        </div>
      )}
    </div>
  )
}
