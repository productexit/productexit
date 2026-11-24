import type { ComponentType, SVGProps } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router'
import { useUnreadCount } from '../features/messages/api'
import { useSellerNdas } from '../features/nda/api'
import { useStudioProducts } from '../features/studio/api'
import { BoxIcon, CardIcon, ChatIcon, GearIcon, LockIcon, MessageIcon, TransferIcon } from './icons'
import { Logo } from './logo'
import { PageTransition } from './page-transition'
import { UserMenu } from './user-menu'

type NavItem = { label: string; icon: ComponentType<SVGProps<SVGSVGElement>>; to?: string; badge?: number }

function navItemClass(on: boolean): string {
  return `flex items-center gap-3 rounded-xl border px-4 py-3 text-[17px] whitespace-nowrap ${
    on ? 'border-slate-200 bg-white font-semibold shadow-sm' : 'border-transparent text-slate-700 hover:bg-white/70 hover:text-ink'
  }`
}

function NavBadge({ n }: { n: number }) {
  return (
    <span className="ml-auto rounded-full bg-orange-600 px-2 text-sm font-semibold text-white" aria-label={`${n} pending`}>
      {n}
    </span>
  )
}

/** Listings stays current on the table and on a single listing. /studio is a prefix of the other links, so NavLink's match would light it up there too. */
function ListingsLink({ pathname, icon: Icon, label, badge }: { pathname: string; icon: NavItem['icon']; label: string; badge?: number }) {
  const on = pathname === '/studio' || pathname.startsWith('/studio/listings')
  return (
    <Link to="/studio" aria-current={on ? 'page' : undefined} className={navItemClass(on)}>
      <Icon className="size-5" /> {label}
      {badge ? <NavBadge n={badge} /> : null}
    </Link>
  )
}

/** Seller workspace chrome: Studio header and sidebar. */
export function StudioLayout() {
  const { pathname } = useLocation()
  const products = useStudioProducts()
  const unreadMessages = useUnreadCount().data ?? 0
  const pendingOffers = products.data?.reduce((n, p) => n + p.pendingOffers, 0) ?? 0
  const pendingNdas = useSellerNdas().data?.filter((n) => n.status === 'pending').length ?? 0

  const nav: NavItem[] = [
    { label: 'Listings', icon: BoxIcon, to: '/studio' },
    { label: 'Offers', icon: ChatIcon, to: '/studio/offers', badge: pendingOffers },
    { label: 'NDAs', icon: LockIcon, to: '/studio/ndas', badge: pendingNdas },
    { label: 'Messages', icon: MessageIcon, to: '/studio/messages', badge: unreadMessages },
    { label: 'Deals & handovers', icon: TransferIcon, to: '/studio/deals' },
    { label: 'Payouts', icon: CardIcon },
    { label: 'Settings', icon: GearIcon, to: '/studio/settings' },
  ]

  return (
    <div className="flex min-h-screen flex-col bg-slate-50">
      <header className="border-b border-slate-200 bg-white">
        <div className="flex items-center gap-4 px-6 py-3.5">
          <Link to="/studio" aria-label="Sellbility Studio" className="flex items-center gap-2.5">
            <Logo />
            <span className="rounded-md bg-ink px-2 py-0.5 font-mono text-xs text-white">studio</span>
          </Link>
          <div className="ml-auto flex items-center gap-4">
            <Link
              to="/"
              className="press rounded-lg bg-brand-600 px-4 py-2 text-[15px] font-semibold text-white hover:bg-brand-700"
            >
              Marketplace
            </Link>
            <UserMenu showName={false} />
          </div>
        </div>
      </header>
      <div className="flex flex-1 flex-col md:flex-row">
        <nav aria-label="Studio" className="shrink-0 border-b border-slate-200 p-4 md:w-64 md:border-r-0 md:border-b-0">
          <ul className="flex gap-1 overflow-x-auto md:flex-col">
            {nav.map(({ label, icon: Icon, to, badge }) => (
              <li key={label}>
                {to ? (
                  to === '/studio' ? (
                    <ListingsLink pathname={pathname} icon={Icon} label={label} badge={badge} />
                  ) : (
                    <NavLink
                      to={to}
                      end={to !== '/studio/messages'}
                      className={({ isActive }) => navItemClass(isActive)}
                    >
                      <Icon className="size-5" /> {label}
                      {badge ? <NavBadge n={badge} /> : null}
                    </NavLink>
                  )
                ) : (
                  // Not built yet: shown so the workspace's shape is clear, but not a link.
                  <span aria-disabled="true" title="Coming soon" className="flex cursor-default items-center gap-3 px-4 py-3 text-[17px] whitespace-nowrap text-slate-400">
                    <Icon className="size-5" /> {label}
                    {badge ? (
                      <span className="ml-auto rounded-full bg-orange-600 px-2 text-sm font-semibold text-white" aria-label={`${badge} pending`}>
                        {badge}
                      </span>
                    ) : null}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </nav>
        <main className="min-w-0 flex-1 p-6 md:pt-8 md:pr-10">
          <PageTransition>
            <Outlet />
          </PageTransition>
        </main>
      </div>
    </div>
  )
}
