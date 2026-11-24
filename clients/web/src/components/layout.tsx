import { useEffect } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router'
import { useAuth } from '../features/auth/auth-context'
import { Logo } from './logo'
import { PageTransition } from './page-transition'
import { UnreadBadge } from '../features/messages/unread-badge'
import { NotificationBell } from '../features/notifications/bell'
import { UserMenu } from './user-menu'
import { EmailNotVerifiedDialogHost, VerifyEmailBanner } from '../features/auth/verify-email'
import { Analytics } from '../features/platform/analytics'
import { PendingWatchHost } from '../features/watch/watch-button'
import { CookieNotice } from '../features/legal/cookie-notice'
import { ReacceptanceHost } from '../features/legal/reacceptance'
import { RateLimitToastHost } from '../features/platform/toast'

/** Every legal document, linked from the footer of every page. */
const legalLinks = [
  { to: '/legal/terms', label: 'Terms' },
  { to: '/legal/privacy', label: 'Privacy' },
  { to: '/legal/fees', label: 'Fees' },
  { to: '/legal/acceptable-use', label: 'Acceptable use' },
  { to: '/legal/cookies', label: 'Cookies' },
]

const navClass = ({ isActive }: { isActive: boolean }) =>
  `rounded-lg px-3 py-2 text-[15px] font-medium ${
    isActive ? 'bg-slate-100 text-ink' : 'text-slate-600 hover:bg-slate-50 hover:text-ink'
  }`

/** Scroll to #hash targets after client-side navigation. */
function useScrollToHash() {
  const { hash, pathname, search } = useLocation()
  useEffect(() => {
    if (!hash) return
    const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    document.getElementById(decodeURIComponent(hash.slice(1)))?.scrollIntoView({ behavior: reduce ? 'auto' : 'smooth' })
  }, [hash, pathname, search])
}

export function Layout() {
  const auth = useAuth()
  useScrollToHash()

  const signedIn = auth.status === 'authenticated'
  const sellHref = signedIn ? '/studio' : '/signup'

  return (
    <div className="flex min-h-screen flex-col">
      <header className="sticky top-0 z-20 border-b border-slate-200 bg-white/95 backdrop-blur">
        <nav className="mx-auto flex max-w-7xl items-center gap-6 px-6 py-3.5 lg:px-10" aria-label="Main">
          <Link to="/" aria-label="Product Exit home" className="shrink-0">
            <Logo />
          </Link>

          <div className="hidden items-center gap-1 md:flex">
            <NavLink to="/" end className={navClass}>
              Marketplace
            </NavLink>
            <NavLink to={sellHref} className={navClass}>
              Sell your SaaS
            </NavLink>
            <NavLink to="/valuation" className={navClass}>
              Valuation
            </NavLink>
            <NavLink to="/pricing" className={navClass}>
              Pricing
            </NavLink>
            {signedIn ? (
              <>
                <NavLink to="/deals" className={navClass}>
                  My deals
                </NavLink>
                <NavLink to="/messages" className={(s) => `${navClass(s)} flex items-center gap-2`}>
                  Messages
                  <UnreadBadge className="text-xs" />
                </NavLink>
              </>
            ) : (
              <>
                <Link to={{ pathname: '/', hash: 'how-it-works' }} className={navClass({ isActive: false })}>
                  How it works
                </Link>
                <Link to={{ pathname: '/', hash: 'pricing' }} className={navClass({ isActive: false })}>
                  Pricing
                </Link>
              </>
            )}
          </div>

          <div className="ml-auto flex shrink-0 items-center gap-2">
            {signedIn ? (
              <>
                <NotificationBell />
                <UserMenu />
              </>
            ) : (
              <>
                <NavLink to="/login" className="rounded-lg px-4 py-2 text-[15px] font-medium text-ink hover:bg-slate-100">
                  Sign in
                </NavLink>
                <Link
                  to="/signup"
                  className="press rounded-lg bg-ink px-4 py-2.5 text-[15px] font-semibold text-white hover:bg-ink-soft"
                >
                  Start building
                </Link>
              </>
            )}
          </div>
        </nav>
      </header>

      <VerifyEmailBanner />
      <EmailNotVerifiedDialogHost />
      <RateLimitToastHost />
      <Analytics />
      <PendingWatchHost />
      <ReacceptanceHost />
      <CookieNotice />

      <PageTransition className="flex-1">
        <main>
          <Outlet />
        </main>
      </PageTransition>

      <footer className="border-t border-slate-200">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-6 py-6 text-sm text-slate-500 lg:px-10">
          <p>© {new Date().getFullYear()} Product Exit · productexit.com · SaaS acquisitions only</p>
          <ul className="flex flex-wrap gap-5 text-slate-600">
            {legalLinks.map((l) => (
              <li key={l.to}>
                <Link to={l.to} className="hover:text-ink">{l.label}</Link>
              </li>
            ))}
            <li>
              <Link to={{ pathname: '/', hash: 'how-it-works' }} className="hover:text-ink">How escrow works</Link>
            </li>
            <li>
              <Link to="/help" className="hover:text-ink">Help</Link>
            </li>
          </ul>
        </div>
      </footer>
    </div>
  )
}
