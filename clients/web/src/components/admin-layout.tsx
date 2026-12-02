import { Suspense } from 'react'
import { NavLink, Outlet } from 'react-router'
import { useStaffQueues } from '../features/admin/listings-api'
import { useAuth } from '../features/auth/auth-context'
import { RouteFallback } from './route-fallback'

type NavItem = { to: string; label: string; hint: string; adminOnly: boolean; badge?: 'pendingReview' | 'openFlags' | 'openDisputes' | 'openReports' | 'openReviewReports' }

const nav: NavItem[] = [
  { to: '/admin/listings', label: 'Listings', hint: 'Review, flag, take down', adminOnly: false, badge: 'pendingReview' },
  { to: '/admin/disputes', label: 'Disputes', hint: 'Issues on deals', adminOnly: false, badge: 'openDisputes' },
  { to: '/admin/reports', label: 'Message reports', hint: 'Reported messages', adminOnly: false, badge: 'openReports' },
  { to: '/admin/review-reports', label: 'Review reports', hint: 'Reported reviews', adminOnly: false, badge: 'openReviewReports' },
  { to: '/admin/legal', label: 'Legal', hint: 'Terms, privacy, fees', adminOnly: true },
  { to: '/admin/users', label: 'People', hint: 'Look up, suspend, grant roles', adminOnly: true },
  { to: '/admin/audit', label: 'Audit log', hint: 'Money, roles, and other changes', adminOnly: true },
  { to: '/admin/proof-of-funds', label: 'Proof of funds', hint: 'Review buyer statements', adminOnly: true },
  { to: '/admin/api-keys', label: 'API keys', hint: 'Partner access to listings', adminOnly: true },
  { to: '/admin/integrations', label: 'Integrations', hint: 'Stripe, Checkr, Escrow.com, Turnstile, email', adminOnly: true },
  { to: '/admin/kpis', label: 'KPIs', hint: 'Signups, GMV, revenue, queues', adminOnly: true },
  { to: '/admin/settings', label: 'Settings', hint: 'Identity check threshold', adminOnly: true },
  { to: '/admin/billing', label: 'Billing', hint: 'Revenue, catalog, review calls', adminOnly: true },
  { to: '/admin/emails', label: 'Email templates', hint: 'What people receive', adminOnly: true },
  { to: '/admin/waitlist', label: 'Waitlist', hint: 'Launch mode and signups', adminOnly: true },
  { to: '/admin/valuation-leads', label: 'Valuation leads', hint: 'Calculator sign-ups', adminOnly: true },
  { to: '/admin/case-studies', label: 'Success stories', hint: 'Write up consented sales', adminOnly: true },
  { to: '/admin/categories', label: 'Category pages', hint: 'Landing-page intros', adminOnly: true },
  { to: '/admin/referrals', label: 'Referrals', hint: 'Flagged referrals and payouts', adminOnly: true },
  { to: '/admin/leads', label: 'Managed sales', hint: 'Seller enquiries and fees', adminOnly: true },
  { to: '/admin/reviews', label: 'Reviews', hint: 'Assisted due diligence', adminOnly: false },
]

/** Admin portal chrome: a title and a section menu beside the page. Support staff see the queues only. */
export function AdminLayout() {
  const auth = useAuth()
  const isAdmin = auth.status === 'authenticated' && auth.user.platformRole === 'admin'
  const queues = useStaffQueues()
  const items = nav.filter((i) => isAdmin || !i.adminOnly)
  return (
    <div className="bg-slate-50">
      <div className="mx-auto flex max-w-6xl flex-col gap-8 px-6 py-10 lg:flex-row lg:px-10">
        <aside className="shrink-0 lg:w-60">
          <h1 className="font-display text-4xl">Admin</h1>
          <nav aria-label="Admin" className="mt-6">
            <ul className="flex gap-1 overflow-x-auto lg:flex-col">
              {items.map((item) => {
                const count = item.badge && queues.data ? queues.data[item.badge] : 0
                return (
                  <li key={item.to}>
                    <NavLink
                      to={item.to}
                      className={({ isActive }) =>
                        `block rounded-xl border px-4 py-3 whitespace-nowrap ${
                          isActive
                            ? 'border-slate-200 bg-white font-semibold shadow-sm'
                            : 'border-transparent text-slate-700 hover:bg-white/70 hover:text-ink'
                        }`
                      }
                    >
                      {item.label}
                      {count > 0 && (
                        <span className="ml-2 rounded-full bg-red-600 px-2 py-0.5 text-xs font-semibold text-white" aria-label={`${count} waiting`}>
                          {count}
                        </span>
                      )}
                      <span className="hidden text-sm font-normal text-slate-500 lg:block">{item.hint}</span>
                    </NavLink>
                  </li>
                )
              })}
            </ul>
          </nav>
        </aside>
        <main className="min-w-0 flex-1">
          <Suspense fallback={<RouteFallback />}>
            <Outlet />
          </Suspense>
        </main>
      </div>
    </div>
  )
}
