import { useEffect, useRef, useState, type ComponentType, type ReactNode, type SVGProps } from 'react'
import { Link, useLocation } from 'react-router'
import { useAuth } from '../features/auth/auth-context'
import { UnreadBadge } from '../features/messages/unread-badge'
import { initials } from '../lib/format'
import { BoxIcon, CardIcon, HeartIcon, LogOutIcon, MessageIcon, SearchIcon, ShieldCheckIcon, TransferIcon, UserIcon } from './icons'
import { IdentityBadge, VerifiedBadge } from './verified-badge'

type MenuIcon = ComponentType<SVGProps<SVGSVGElement>>

type MenuItem = {
  label: string
  to: string
  icon: MenuIcon
  badge?: ReactNode
}

type MenuGroup = { label: string; items: MenuItem[] }

function currentItem(pathname: string, to: string): boolean {
  return pathname === to || pathname.startsWith(`${to}/`)
}

function Avatar({ url, name, className }: { url: string; name: string; className: string }) {
  if (url) return <img src={url} alt="" className={`rounded-full object-cover ${className}`} />
  return (
    <span className={`flex items-center justify-center rounded-full bg-brand-50 font-semibold text-brand-700 ${className}`} aria-hidden="true">
      {initials(name)}
    </span>
  )
}

/** Avatar button with a grouped account menu (signed-in users only). */
export function UserMenu({ showName = true }: { showName?: boolean }) {
  const auth = useAuth()
  const { pathname } = useLocation()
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
  const closeMenu = () => setOpen(false)

  const groups: MenuGroup[] = [
    {
      label: 'Account',
      items: [
        { label: 'Profile', to: '/profile', icon: UserIcon },
        { label: 'Buyer profile', to: '/account/buyer-profile', icon: UserIcon },
        { label: 'Billing', to: '/account/billing', icon: CardIcon },
        { label: 'Team', to: '/account/team', icon: UserIcon },
        { label: 'Security', to: '/account/security', icon: ShieldCheckIcon },
        { label: 'Your data', to: '/account/data', icon: UserIcon },
        { label: 'Referrals', to: '/account/referrals', icon: TransferIcon },
      ],
    },
    {
      label: 'Marketplace',
      items: [
        { label: 'Watchlist', to: '/watchlist', icon: HeartIcon },
        { label: 'Saved searches', to: '/account/saved-searches', icon: SearchIcon },
        { label: 'Invitations', to: '/account/invitations', icon: MessageIcon },
        { label: 'Messages', to: '/messages', icon: MessageIcon, badge: <UnreadBadge /> },
        { label: 'My deals', to: '/deals', icon: TransferIcon },
      ],
    },
    {
      label: 'Selling',
      items: [{ label: 'Studio', to: '/studio', icon: BoxIcon }],
    },
  ]
  if (auth.user.platformRole !== 'user') {
    groups.push({
      label: 'Staff',
      items: [{ label: 'Admin portal', to: '/admin', icon: ShieldCheckIcon }],
    })
  }

  // Three columns on wide screens: Account | Marketplace | Selling and Staff.
  // Two columns on small screens, where the Selling column wraps below.
  const columns: MenuGroup[][] = [groups.slice(0, 1), groups.slice(1, 2), groups.slice(2)]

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
          <Avatar url={auth.user.avatarUrl} name={name} className="size-9 text-sm" />
          {clear && (
            <VerifiedBadge
              decorative
              className={`absolute -right-1 -bottom-1 size-4 ring-2 ring-white ${showName ? 'xl:hidden' : ''}`}
            />
          )}
        </span>
        <span className="sr-only">{name}</span>
        {showName && (
          <span aria-hidden="true" className="hidden min-w-0 items-center gap-1.5 text-[15px] font-medium xl:flex">
            <span className="max-w-40 truncate">{name}</span>
            {identityVerified && <IdentityBadge decorative className="size-4 shrink-0" />}
            {clear && <VerifiedBadge decorative className="size-4 shrink-0" />}
          </span>
        )}
      </button>
      {open && (
        <div
          role="menu"
          aria-label="Account menu"
          className="absolute right-0 z-30 mt-2 w-[min(42rem,calc(100vw-1.5rem))] origin-top-right animate-pop overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-lg shadow-slate-900/5"
        >
          <div className="flex items-center gap-3 border-b border-slate-100 bg-slate-50 px-3.5 py-3">
            <Avatar url={auth.user.avatarUrl} name={name} className="size-10 text-sm" />
            <div className="min-w-0">
              <p className="flex items-center gap-1.5 text-sm font-semibold">
                <span className="truncate">{name}</span>
                {identityVerified && <IdentityBadge decorative className="size-4" />}
                {clear && <VerifiedBadge decorative className="size-4" />}
              </p>
              <p className="truncate text-xs text-slate-500">{auth.user.email}</p>
            </div>
          </div>
          <div className="grid grid-cols-2 gap-x-2 gap-y-1 p-2 sm:grid-cols-3 sm:gap-x-4 sm:p-3">
            {columns.map((column, index) => (
              <div key={index} className="min-w-0">
                {column.map((group) => (
                  <div key={group.label} role="group" aria-label={group.label} className="mt-2 first:mt-0">
                    <p aria-hidden="true" className="px-2.5 pt-1.5 pb-0.5 text-[11px] font-semibold tracking-wider text-slate-400 uppercase">
                      {group.label}
                    </p>
                    {group.items.map((item) => {
                      const current = currentItem(pathname, item.to)
                      const Icon = item.icon
                      return (
                        <Link
                          key={item.to}
                          role="menuitem"
                          to={item.to}
                          aria-current={current ? 'page' : undefined}
                          onClick={closeMenu}
                          className={`flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm hover:bg-slate-100 ${
                            current ? 'bg-slate-100 font-semibold' : 'font-medium'
                          }`}
                        >
                          <Icon className={`size-4 shrink-0 ${current ? 'text-ink' : 'text-slate-500'}`} />
                          <span className="min-w-0 flex-1">{item.label}</span>
                          {item.badge}
                        </Link>
                      )
                    })}
                  </div>
                ))}
              </div>
            ))}
          </div>
          <div className="border-t border-slate-100 p-1.5">
            <button
              role="menuitem"
              type="button"
              onClick={() => {
                closeMenu()
                void auth.logout()
              }}
              className="flex w-full cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm font-medium text-slate-600 hover:bg-slate-100 active:scale-100"
            >
              <LogOutIcon className="size-4 shrink-0" />
              Log out
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
