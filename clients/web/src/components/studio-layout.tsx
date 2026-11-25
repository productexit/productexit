import type { ComponentType, SVGProps } from 'react'
import { Link, Outlet, useLocation } from 'react-router'
import { EmailNotVerifiedDialogHost, VerifyEmailBanner } from '../features/auth/verify-email'
import { StepUpHost } from '../features/security/step-up-dialog'
import { RateLimitToastHost } from '../features/platform/toast'
import { ReacceptanceHost } from '../features/legal/reacceptance'
import { useUnreadCount } from '../features/messages/api'
import { NotificationBell } from '../features/notifications/bell'
import { useSellerNdas } from '../features/nda/api'
import { useStudioProducts } from '../features/studio/api'
import { BoxIcon, CardIcon, ChatIcon, GearIcon, LockIcon, MessageIcon, TransferIcon } from './icons'
import { Logo } from './logo'
import { PageTransition } from './page-transition'
import { UserMenu } from './user-menu'

type NavItem = { label: string; icon: ComponentType<SVGProps<SVGSVGElement>>; to?: string; badge?: number }

type NavGroup = { label: string; items: NavItem[] }

function navItemClass(on: boolean): string {
  return `flex items-center gap-3 rounded-xl border px-4 py-3 text-[17px] whitespace-nowrap ${
    on ? 'border-slate-200 bg-white font-semibold shadow-sm' : 'border-transparent text-slate-700 hover:bg-white/70 hover:text-ink'
  }`
}

/** Listings covers the table and a single listing. Messages covers a thread. Other links are exact. */
function itemCurrent(pathname: string, to: string): boolean {
  if (to === '/studio') return pathname === '/studio' || pathname.startsWith('/studio/listings')
  if (to === '/studio/messages') return pathname === to || pathname.startsWith(`${to}/`)
  return pathname === to
}

function NavBadge({ n }: { n: number }) {
  return (
    <span className="ml-auto rounded-full bg-orange-600 px-2 text-sm font-semibold text-white" aria-label={`${n} pending`}>
      {n}
    </span>
  )
}

function NavRow({ item, pathname }: { item: NavItem; pathname: string }) {
  const Icon = item.icon
  if (!item.to) {
    // Not built yet: shown so the workspace's shape is clear, but not a link.
    return (
      <span aria-disabled="true" title="Coming soon" className="flex cursor-default items-center gap-3 px-4 py-3 text-[17px] whitespace-nowrap text-slate-400">
        <Icon className="size-5" /> {item.label}
      </span>
    )
  }
  const on = itemCurrent(pathname, item.to)
  return (
    <Link to={item.to} aria-current={on ? 'page' : undefined} className={navItemClass(on)}>
      <Icon className="size-5" /> {item.label}
      {item.badge ? <NavBadge n={item.badge} /> : null}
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

  const groups: NavGroup[] = [
    {
      label: 'Selling',
      items: [{ label: 'Listings', icon: BoxIcon, to: '/studio' }],
    },
    {
      label: 'Buyers',
      items: [
        { label: 'Offers', icon: ChatIcon, to: '/studio/offers', badge: pendingOffers },
        { label: 'NDAs', icon: LockIcon, to: '/studio/ndas', badge: pendingNdas },
        { label: 'Messages', icon: MessageIcon, to: '/studio/messages', badge: unreadMessages },
      ],
    },
    {
      label: 'Deals',
      items: [
        { label: 'Deals & handovers', icon: TransferIcon, to: '/studio/deals' },
        { label: 'Payouts', icon: CardIcon },
      ],
    },
    {
      label: 'Studio',
      items: [{ label: 'Settings', icon: GearIcon, to: '/studio/settings' }],
    },
  ]

  return (
    <div className="flex min-h-screen flex-col bg-slate-50">
      <header className="border-b border-slate-200 bg-white">
        <div className="flex items-center gap-4 px-6 py-3.5">
          <Link to="/studio" aria-label="Product Exit Studio" className="flex items-center gap-2.5">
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
            <NotificationBell />
            <UserMenu showName={false} />
          </div>
        </div>
      </header>
      <VerifyEmailBanner />
      <EmailNotVerifiedDialogHost />
      <StepUpHost />
      <RateLimitToastHost />
      <ReacceptanceHost />
      <div className="flex flex-1 flex-col md:flex-row">
        <nav aria-label="Studio" className="shrink-0 border-b border-slate-200 p-4 md:w-64 md:border-r-0 md:border-b-0">
          <div className="flex gap-1 overflow-x-auto md:block md:overflow-visible">
            {groups.map((group, index) => (
              <div
                key={group.label}
                role="group"
                aria-label={group.label}
                className={index > 0 ? 'contents md:mt-3 md:block md:border-t md:border-slate-200 md:pt-3' : 'contents md:block'}
              >
                <p aria-hidden="true" className="hidden px-4 pb-1 text-[11px] font-semibold tracking-wider text-slate-400 uppercase md:block">
                  {group.label}
                </p>
                <ul className="contents md:flex md:flex-col md:gap-1">
                  {group.items.map((item) => (
                    <li key={item.label} className="shrink-0">
                      <NavRow item={item} pathname={pathname} />
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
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
