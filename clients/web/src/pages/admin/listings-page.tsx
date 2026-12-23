import { useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useAdminListings, type AdminListingFilters, type AdminListingRow } from '../../features/admin/listings-api'
import { listingStatusLabel, listingStatusTone } from '../../features/studio/labels'
import { listingStatusSchema } from '../../features/studio/schemas'
import { money, shortDate } from '../../lib/format'

const inputClass =
  'rounded-lg border border-slate-300 bg-white px-3 py-2 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

/** Every listing in any state, with the review queue one click away. */
export function AdminListingsPage() {
  const [params, setParams] = useSearchParams()
  const [draft, setDraft] = useState(params.get('q') ?? '')
  const filters: AdminListingFilters = {
    status: params.get('status') ?? '',
    query: params.get('q') ?? '',
    flagged: params.get('flagged') === 'true',
  }
  const listings = useAdminListings(filters)

  function update(next: Partial<Record<'status' | 'q' | 'flagged', string>>) {
    const merged = new URLSearchParams(params)
    for (const [k, v] of Object.entries(next)) {
      if (v) merged.set(k, v)
      else merged.delete(k)
    }
    setParams(merged, { replace: true })
  }

  function onSearch(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    update({ q: draft.trim() })
  }

  const rows = listings.data?.pages.flatMap((p) => p.listings) ?? []

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Listings</h2>
      <p className="mt-1 text-slate-600">Every listing in every state. Names are shown as the seller wrote them.</p>

      <div className="mt-4 flex flex-wrap gap-2" role="group" aria-label="Quick filters">
        <button type="button" onClick={() => update({ status: 'pending_review', flagged: '' })} className="rounded-full border border-slate-300 px-3 py-1 text-sm font-semibold hover:bg-white">
          Review queue
        </button>
        <button type="button" onClick={() => update({ flagged: 'true', status: '' })} className="rounded-full border border-slate-300 px-3 py-1 text-sm font-semibold hover:bg-white">
          Flagged
        </button>
        <button type="button" onClick={() => setParams({}, { replace: true })} className="rounded-full px-3 py-1 text-sm font-semibold text-slate-600 hover:bg-white">
          Clear
        </button>
      </div>

      <form onSubmit={onSearch} className="mt-4 flex flex-wrap gap-2">
        <label htmlFor="listing-search" className="sr-only">Search listings</label>
        <input
          id="listing-search"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder="Product, seller, email, or listing id"
          className={`${inputClass} min-w-64 flex-1`}
        />
        <label htmlFor="listing-status" className="sr-only">Status</label>
        <select id="listing-status" value={filters.status} onChange={(e) => update({ status: e.target.value })} className={inputClass}>
          <option value="">Any status</option>
          {listingStatusSchema.options.map((s) => (
            <option key={s} value={s}>{listingStatusLabel(s)}</option>
          ))}
        </select>
        <label className="flex items-center gap-2 text-[15px]">
          <input type="checkbox" checked={filters.flagged} onChange={(e) => update({ flagged: e.target.checked ? 'true' : '' })} />
          Flagged only
        </label>
        <button type="submit" className="press rounded-lg bg-ink px-4 py-2 text-[15px] font-semibold text-white hover:bg-ink-soft">
          Search
        </button>
      </form>

      <section className="relative mt-6 overflow-x-auto rounded-2xl border border-slate-200 bg-white" aria-live="polite">
        {listings.isPending ? (
          <p className="p-6 text-slate-500 animate-loading">Loading listings…</p>
        ) : listings.isLoadingError ? (
          <p role="alert" className="p-6 text-red-700">{listings.error.message}</p>
        ) : rows.length === 0 ? (
          <p className="p-6 text-slate-600">No listings match.</p>
        ) : (
          <table className="w-full text-left text-[15px]">
            <thead className="border-b border-slate-200 text-sm text-slate-500">
              <tr>
                <th className="px-4 py-3 font-medium">Listing</th>
                <th className="px-4 py-3 font-medium">Seller</th>
                <th className="px-4 py-3 font-medium">Status</th>
                <th className="px-4 py-3 font-medium">Price</th>
                <th className="px-4 py-3 font-medium">Offers</th>
                <th className="px-4 py-3 font-medium">Flags</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((l) => (
                <Row key={l.id} l={l} />
              ))}
            </tbody>
          </table>
        )}
        {listings.isFetchNextPageError && <p role="alert" className="p-3 text-center text-red-700">{listings.error.message}</p>}
        {listings.hasNextPage && (
          <div className="border-t border-slate-200 p-3 text-center">
            <button
              type="button"
              onClick={() => void listings.fetchNextPage()}
              disabled={listings.isFetchingNextPage}
              className="rounded-lg px-4 py-2 font-semibold text-brand-700 hover:bg-slate-50 disabled:opacity-60"
            >
              {listings.isFetchingNextPage ? 'Loading…' : 'Load more'}
            </button>
          </div>
        )}
      </section>
    </div>
  )
}

function Row({ l }: { l: AdminListingRow }) {
  return (
    <tr className="border-b border-slate-100 last:border-0">
      <td className="px-4 py-3">
        <Link to={`/admin/listings/${l.id}`} className="font-semibold text-brand-700 hover:text-brand-900">{l.name}</Link>
        <div className="text-sm text-slate-500">
          {l.listingType === 'auction' ? 'Auction · ' : ''}
          {l.publishedAt ? `published ${shortDate(l.publishedAt)}` : l.submittedAt ? `submitted ${shortDate(l.submittedAt)}` : `created ${shortDate(l.createdAt)}`}
          {l.verifications.length > 0 && ` · verified: ${l.verifications.join(', ')}`}
        </div>
      </td>
      <td className="px-4 py-3">
        <Link to={`/admin/users/${l.sellerId}`} className="hover:underline">{l.sellerName}</Link>
      </td>
      <td className="px-4 py-3">
        <span className={`rounded-full px-2.5 py-0.5 text-sm font-semibold ${listingStatusTone(l.status)}`}>{listingStatusLabel(l.status)}</span>
      </td>
      <td className="px-4 py-3 font-mono">{money(l.askingPriceCents, l.currency)}</td>
      <td className="px-4 py-3">{l.offerCount}</td>
      <td className="px-4 py-3">
        {l.openFlags > 0 ? (
          <span className="rounded-full bg-red-50 px-2.5 py-0.5 text-sm font-semibold text-red-700">{l.openFlags}</span>
        ) : (
          <span className="text-slate-500">0</span>
        )}
      </td>
    </tr>
  )
}
