import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { useStaffQueues } from '../../features/admin/listings-api'
import { visibleAdminNav, type QueueKey } from '../../features/admin/nav'
import { useAuth } from '../../features/auth/auth-context'
import { formatCount } from '../../lib/format'

const card = 'rounded-2xl border border-slate-200 bg-white'

const queueTiles: { key: QueueKey; label: string; to: string }[] = [
  { key: 'pendingReview', label: 'Listings to review', to: '/admin/listings?status=pending_review' },
  { key: 'openFlags', label: 'Flagged listings', to: '/admin/listings?flagged=true' },
  { key: 'openDisputes', label: 'Open disputes', to: '/admin/disputes' },
  { key: 'openReports', label: 'Reported messages', to: '/admin/reports' },
  { key: 'openReviewReports', label: 'Reported reviews', to: '/admin/review-reports' },
  { key: 'boostsToReview', label: 'Boosts to review', to: '/admin/boosts' },
  { key: 'boostsNeedRefund', label: 'Boost refunds to issue', to: '/admin/boosts?tab=needs_refund' },
]

/** The portal's landing page: account search, what is waiting, and every section by group. */
export function AdminHomePage() {
  const auth = useAuth()
  const isAdmin = auth.status === 'authenticated' && auth.user.platformRole === 'admin'
  const queues = useStaffQueues()
  const groups = visibleAdminNav(isAdmin)
    .map((g) => ({ ...g, items: g.items.filter((i) => i.to !== '/admin') }))
    .filter((g) => g.items.length > 0)
  const waiting = queues.data ? queueTiles.reduce((n, t) => n + queues.data[t.key], 0) : 0

  return (
    <div className="space-y-8">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">Home</h2>
        <p className="mt-1 text-slate-600">What's waiting, and a way into every part of the portal.</p>
      </header>

      {isAdmin && <AccountSearch />}

      <section aria-labelledby="admin-waiting-heading">
        <h3 id="admin-waiting-heading" className="text-lg font-bold">Needs attention</h3>
        {queues.isPending ? (
          <p className="mt-2 text-slate-500" aria-busy="true">Loading…</p>
        ) : queues.isLoadingError ? (
          <p role="alert" className="mt-2 text-red-700">{queues.error.message}</p>
        ) : (
          <>
            {waiting === 0 && <p className="mt-1 text-slate-600">Nothing is waiting. Every queue is clear.</p>}
            <ul className="mt-3 grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
              {queueTiles.map((t) => {
                const n = queues.data[t.key]
                return (
                  <li key={t.key}>
                    <Link
                      to={t.to}
                      className={`${card} block h-full p-4 hover:border-slate-300 hover:shadow-sm ${n > 0 ? 'border-red-200 bg-red-50/40' : ''}`}
                    >
                      <span className={`block text-3xl font-bold tracking-tight ${n > 0 ? 'text-red-700' : 'text-slate-400'}`}>{formatCount(n)}</span>
                      <span className="mt-1 block text-sm font-medium text-slate-700">{t.label}</span>
                    </Link>
                  </li>
                )
              })}
            </ul>
          </>
        )}
      </section>

      <section aria-labelledby="admin-sections-heading">
        <h3 id="admin-sections-heading" className="text-lg font-bold">All sections</h3>
        <div className="mt-3 grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {groups.map((group) => (
            <div key={group.label} className={`${card} p-5`}>
              <h4 className="text-[11px] font-semibold tracking-wider text-slate-500 uppercase">{group.label}</h4>
              <ul className="mt-2 space-y-2">
                {group.items.map((item) => (
                  <li key={item.to}>
                    <Link to={item.to} className="font-semibold text-brand-700 hover:text-brand-900">{item.label}</Link>
                    <p className="text-sm text-slate-500">{item.hint}</p>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      </section>
    </div>
  )
}

function AccountSearch() {
  const navigate = useNavigate()
  const [q, setQ] = useState('')
  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const query = q.trim()
    void navigate(query ? `/admin/users?q=${encodeURIComponent(query)}` : '/admin/users')
  }
  return (
    <form onSubmit={onSubmit} className={`${card} flex flex-wrap items-center gap-2 p-4`} role="search">
      <label htmlFor="admin-home-search" className="w-full text-sm font-semibold text-slate-700">Find an account</label>
      <input
        id="admin-home-search"
        value={q}
        onChange={(e) => setQ(e.target.value)}
        placeholder="Name, email, or account id"
        className="min-w-64 flex-1 rounded-lg border border-slate-300 bg-white px-3 py-2 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
      />
      <button type="submit" className="press rounded-lg bg-brand-600 px-4 py-2 text-[15px] font-semibold text-white hover:bg-brand-700">
        Search
      </button>
    </form>
  )
}
