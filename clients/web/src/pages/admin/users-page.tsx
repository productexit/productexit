import { useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useAdminUsers, type AdminUser, type AdminUserList, type UserFilters, type UserSort } from '../../features/admin/api'
import { SortHeader } from '../../features/admin/sort-header'
import { formatCount, shortDate } from '../../lib/format'
import { platformRoleSchema } from '../../lib/schemas'
import { identityLabel, roleLabel } from '../../features/admin/labels'

const inputClass =
  'rounded-lg border border-slate-300 bg-white px-3 py-2 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

/** Look up any account by name, email or id, then open it. */
export function AdminUsersPage() {
  const [params] = useSearchParams()
  const initial = params.get('q')?.trim() ?? ''
  const [draft, setDraft] = useState(initial)
  const [filters, setFilters] = useState<UserFilters>({ query: initial, role: '', status: '' })
  const [sort, setSort] = useState<UserSort | null>(null)
  const people = useAdminUsers(filters, sort)

  function onSearch(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setFilters((f) => ({ ...f, query: draft.trim() }))
  }

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Accounts</h2>
      <p className="mt-1 text-slate-600">Search by name, email, or account id.</p>

      <form onSubmit={onSearch} className="mt-5 flex flex-wrap gap-2">
        <label htmlFor="admin-search" className="sr-only">Search by name, email, or account id</label>
        <input
          id="admin-search"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder="Name, email, or account id"
          className={`${inputClass} min-w-64 flex-1`}
        />
        <label htmlFor="admin-role" className="sr-only">Role</label>
        <select
          id="admin-role"
          value={filters.role}
          onChange={(e) => setFilters((f) => ({ ...f, role: e.target.value === '' ? '' : platformRoleSchema.parse(e.target.value) }))}
          className={inputClass}
        >
          <option value="">Any role</option>
          {platformRoleSchema.options.map((r) => (
            <option key={r} value={r}>{roleLabel(r)}</option>
          ))}
        </select>
        <label htmlFor="admin-status" className="sr-only">Status</label>
        <select
          id="admin-status"
          value={filters.status}
          onChange={(e) => {
            const v = e.target.value
            setFilters((f) => ({ ...f, status: v === 'active' || v === 'suspended' ? v : '' }))
          }}
          className={inputClass}
        >
          <option value="">Any status</option>
          <option value="active">Active</option>
          <option value="suspended">Suspended</option>
        </select>
        <button type="submit" className="press rounded-lg bg-ink px-4 py-2 text-[15px] font-semibold text-white hover:bg-ink-soft">
          Search
        </button>
      </form>

      <section className="mt-6 rounded-2xl border border-slate-200 bg-white p-6" aria-live="polite">
        {people.isPending ? (
          <p className="text-slate-500 animate-loading">Loading people…</p>
        ) : people.isLoadingError ? (
          <p role="alert" className="text-red-700">{people.error.message}</p>
        ) : (
          <>
            <Results people={uniquePeople(people.data.pages)} total={people.data.pages.at(-1)?.total ?? 0} filtered={Boolean(filters.query || filters.role || filters.status)} query={filters.query}
              sort={sort} onSort={setSort} loading={people.isPlaceholderData} />
            {people.isFetchNextPageError && <p role="alert" className="mt-3 text-sm text-red-700">{people.error.message}</p>}
            {people.hasNextPage && (
              <button type="button" aria-disabled={people.isFetchingNextPage} onClick={() => { if (!people.isFetchingNextPage) void people.fetchNextPage() }}
                className="mt-4 rounded-lg border border-slate-300 px-4 py-2 text-[15px] font-semibold hover:bg-slate-50 aria-disabled:opacity-60">
                {people.isFetchingNextPage ? 'Loading…' : 'Load more'}
              </button>
            )}
          </>
        )}
      </section>
    </div>
  )
}

/** The order the server uses when none is asked for. */
const byName: UserSort = { column: 'name', order: 'asc' }

/** Someone who joins while you page shifts everyone down by one: show each account once. */
function uniquePeople(pages: AdminUserList[]): AdminUser[] {
  return [...new Map(pages.flatMap((p) => p.users).map((u) => [u.id, u])).values()]
}

function Results({ people, total, filtered, query, sort, onSort, loading }: {
  people: AdminUser[]
  total: number
  filtered: boolean
  query: string
  sort: UserSort | null
  onSort: (next: UserSort | null) => void
  loading: boolean
}) {
  const sorting = { sort: sort ?? byName, onSort }
  const summary = filtered
    ? `${formatCount(total)} ${total === 1 ? 'match' : 'matches'}${query ? ` for "${query}"` : ''}`
    : `${formatCount(total)} ${total === 1 ? 'account' : 'accounts'}`
  return (
    <>
      <p className="text-slate-500">{summary}</p>
      {people.length === 0 ? (
        <p className="mt-4 text-slate-600">No accounts match that search.</p>
      ) : (
        <div className="relative mt-3 overflow-x-auto">
          <table className="w-full min-w-[42rem] text-left" aria-busy={loading}>
            <thead>
              <tr className="border-b border-slate-200 text-sm text-slate-500">
                <SortHeader column="name" label="Name" className="py-2 pr-4" {...sorting} />
                <SortHeader column="email" label="Email" className="py-2 pr-4" {...sorting} />
                <SortHeader column="joined" label="Joined" first="desc" className="py-2 pr-4" {...sorting} />
                <SortHeader column="identity" label="Identity" className="py-2 pr-4" {...sorting} />
                <SortHeader column="status" label="Status" className="py-2" {...sorting} />
              </tr>
            </thead>
            <tbody className={loading ? 'opacity-60' : ''}>
              {people.map((p) => (
                <tr key={p.id} className="border-b border-slate-100 last:border-0">
                  <td className="py-3 pr-4 font-medium whitespace-nowrap">
                    <Link to={`/admin/users/${p.id}`} className="text-brand-700 hover:text-brand-900 hover:underline">
                      {p.displayName}
                    </Link>
                    {p.platformRole !== 'user' && (
                      <span className="ml-2 rounded-full bg-slate-100 px-2 py-0.5 text-xs font-semibold text-slate-600">
                        {roleLabel(p.platformRole)}
                      </span>
                    )}
                  </td>
                  <td className="py-3 pr-4 text-slate-600">{p.email}</td>
                  <td className="py-3 pr-4 whitespace-nowrap text-slate-600">{shortDate(p.createdAt)}</td>
                  <td className="py-3 pr-4 whitespace-nowrap">
                    {p.kycStatus === 'verified' ? (
                      <span className="rounded-full bg-brand-50 px-2.5 py-0.5 text-sm font-semibold text-brand-700">{identityLabel(p.kycStatus)}</span>
                    ) : (
                      <span className="text-slate-600">{identityLabel(p.kycStatus)}</span>
                    )}
                  </td>
                  <td className="py-3 whitespace-nowrap">
                    {p.suspendedAt ? (
                      <span className="rounded-full bg-red-50 px-2.5 py-0.5 text-sm font-semibold text-red-700">Suspended</span>
                    ) : (
                      <span className="text-slate-600">Active</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  )
}
