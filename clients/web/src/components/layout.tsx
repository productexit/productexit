import { Suspense, useEffect, useState } from 'react'
import { MAIN_CONTENT_ID, SkipLink } from './skip-link'
import { Link, NavLink, Outlet, useLocation } from 'react-router'
import { useAuth } from '../features/auth/auth-context'
import { Logo } from './logo'
import { PageTransition } from './page-transition'
import { RouteFallback } from './route-fallback'
import { UnreadBadge } from '../features/messages/unread-badge'
import { NotificationBell } from '../features/notifications/bell'
import { SocialAccounts } from './social-accounts'
import { UserMenu } from './user-menu'
import { CloseIcon, MenuIcon } from './icons'
import { EmailNotVerifiedDialogHost, VerifyEmailBanner } from '../features/auth/verify-email'
import { StepUpHost } from '../features/security/step-up-dialog'
import { Analytics } from '../features/platform/analytics'
import { PendingWatchHost } from '../features/watch/watch-button'
import { CookieNotice } from '../features/legal/cookie-notice'
import { ReacceptanceHost } from '../features/legal/reacceptance'
import { SALE_PAGES_ROOT } from '../features/marketplace/sale-pages'
import { RateLimitToastHost } from '../features/platform/toast'
import { COMPANY_LEGAL_NAME, FOOTER_TAGLINE, STORE_TRADEMARKS } from '../lib/positioning'

/** Every legal document, linked from the footer of every page. */
const legalLinks = [
  { to: '/legal/terms', label: 'Terms' },
  { to: '/legal/privacy', label: 'Privacy' },
  { to: '/legal/fees', label: 'Fees' },
  { to: '/legal/acceptable-use', label: 'Acceptable use' },
  { to: '/legal/cookies', label: 'Cookies' },
]

const navClass = ({ isActive }: { isActive: boolean }) =>
  `whitespace-nowrap rounded-lg px-3 py-2 text-[15px] font-medium ${
    isActive ? 'bg-slate-100 text-ink' : 'text-slate-600 hover:bg-slate-50 hover:text-ink'
  }`

function SiteLinks({ signedIn, sellHref, onNavigate }: { signedIn: boolean; sellHref: string; onNavigate?: () => void }) {
  return (
    <>
      <NavLink to="/listings" end className={navClass} onClick={onNavigate}>
        Marketplace
      </NavLink>
      <NavLink to={sellHref} className={navClass} onClick={onNavigate}>
        Sell
      </NavLink>
      <NavLink to="/valuation" className={navClass} onClick={onNavigate}>
        Valuation
      </NavLink>
      <NavLink to="/pricing" className={navClass} onClick={onNavigate}>
        Pricing
      </NavLink>
      {signedIn ? (
        <>
          <NavLink to="/deals" className={navClass} onClick={onNavigate}>
            My deals
          </NavLink>
          <NavLink to="/messages" className={(s) => `${navClass(s)} flex items-center gap-2`} onClick={onNavigate}>
            Messages
            <UnreadBadge className="text-xs" />
          </NavLink>
        </>
      ) : (
        <>
          <Link to={{ pathname: '/', hash: 'how-it-works' }} className={navClass({ isActive: false })} onClick={onNavigate}>
            How it works
          </Link>
        </>
      )}
    </>
  )
}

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
  const { pathname, hash } = useLocation()
  const here = `${pathname}${hash}`
  const [menu, setMenu] = useState({ path: here, open: false })
  const menuOpen = menu.path === here && menu.open
  const setMenuOpen = (open: boolean) => setMenu({ path: here, open })
  useScrollToHash()

  const signedIn = auth.status === 'authenticated'
  const sellHref = signedIn ? '/studio' : '/signup'

  useEffect(() => {
    if (!menuOpen) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMenu({ path: here, open: false })
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [menuOpen, here])

  return (
    <div className="flex min-h-screen flex-col">
      <SkipLink />
      <header className="sticky top-0 z-20 border-b border-slate-200 bg-white/95 backdrop-blur">
        <nav aria-label="Main">
          <div className="mx-auto flex max-w-7xl items-center gap-3 px-4 py-3 sm:gap-4 sm:px-6 sm:py-3.5 xl:gap-6 xl:px-10">
            <Link to="/" aria-label="Product Exit home" className="inline-flex shrink-0 items-center">
              <Logo />
            </Link>

            <div className="hidden shrink-0 items-center gap-1 lg:flex">
              <SiteLinks signedIn={signedIn} sellHref={sellHref} />
            </div>

            <div className="ml-auto flex shrink-0 items-center gap-1.5 sm:gap-2">
              {signedIn ? (
                <>
                  <NotificationBell />
                  <UserMenu />
                </>
              ) : (
                <>
                  <NavLink to="/login" className="whitespace-nowrap rounded-lg px-2.5 py-2 text-[15px] font-medium text-ink hover:bg-slate-100 sm:px-4">
                    Sign in
                  </NavLink>
                  <Link
                    to="/signup"
                    className="press whitespace-nowrap rounded-lg bg-ink px-3 py-2 text-[15px] font-semibold text-white hover:bg-ink-soft sm:px-4 sm:py-2.5"
                  >
                    Start a listing
                  </Link>
                </>
              )}
              <button
                type="button"
                className="flex size-10 cursor-pointer items-center justify-center rounded-lg text-slate-700 hover:bg-slate-100 lg:hidden"
                aria-expanded={menuOpen}
                aria-controls="site-menu"
                onClick={() => setMenuOpen(!menuOpen)}
              >
                {menuOpen ? <CloseIcon className="size-6" /> : <MenuIcon className="size-6" />}
                <span className="sr-only">{menuOpen ? 'Close menu' : 'Open menu'}</span>
              </button>
            </div>
          </div>
          {menuOpen && (
            <div id="site-menu" className="border-t border-slate-200 px-3 py-3 lg:hidden">
              <div className="mx-auto flex max-w-7xl flex-col gap-1">
                <SiteLinks signedIn={signedIn} sellHref={sellHref} onNavigate={() => setMenuOpen(false)} />
              </div>
            </div>
          )}
        </nav>
      </header>

      <VerifyEmailBanner />
      <EmailNotVerifiedDialogHost />
      <StepUpHost />
      <RateLimitToastHost />
      <Analytics />
      <PendingWatchHost />
      <ReacceptanceHost />
      <CookieNotice />

      <PageTransition className="flex-1">
        <main id={MAIN_CONTENT_ID} tabIndex={-1} className="focus:outline-none">
          <Suspense fallback={<RouteFallback />}>
            <Outlet />
          </Suspense>
        </main>
      </PageTransition>

      <footer className="border-t border-slate-200">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-6 py-6 text-sm text-slate-500 lg:px-10">
          <p>
            © {new Date().getFullYear()} {COMPANY_LEGAL_NAME} · Product Exit is a {COMPANY_LEGAL_NAME} service · {FOOTER_TAGLINE}
          </p>
          <ul className="flex flex-wrap gap-5 text-slate-600">
            {legalLinks.map((l) => (
              <li key={l.to}>
                <Link to={l.to} className="hover:text-ink">{l.label}</Link>
              </li>
            ))}
            <li>
              <Link to={SALE_PAGES_ROOT} className="hover:text-ink">Software for sale</Link>
            </li>
            <li>
              <Link to="/sold" className="hover:text-ink">Recently sold</Link>
            </li>
            <li>
              <Link to="/guides" className="hover:text-ink">Guides</Link>
            </li>
            <li>
              <Link to="/newsletter" className="hover:text-ink">Weekly digest</Link>
            </li>
            <li>
              <Link to={{ pathname: '/', hash: 'how-it-works' }} className="hover:text-ink">How it works</Link>
            </li>
            <li>
              <Link to="/help" className="hover:text-ink">Help</Link>
            </li>
            <li>
              <Link to="/about" className="hover:text-ink">About</Link>
            </li>
          </ul>
          <SocialAccounts />
          {/* The image host is allowed in security-headers.conf (img-src). */}
          <a
            href="https://programmerneeds.com/tools/product-exit?utm_source=maker-site&utm_medium=badge&utm_campaign=product-exit"
            target="_blank"
            rel="noopener"
          >
            <img
              src="https://programmerneeds.com/api/badge/product-exit?v=10"
              alt="Find Product Exit on ProgrammerNeeds"
              width="220"
              height="54"
              loading="lazy"
            />
          </a>
          <p className="w-full text-xs">{STORE_TRADEMARKS}</p>
        </div>
      </footer>
    </div>
  )
}
