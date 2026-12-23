import { useState } from 'react'
import { Link } from 'react-router'
import { useAdminDisputes, type AdminDisputeRow } from '../../features/admin/disputes-api'
import { money, shortDate } from '../../lib/format'

const OLD_HOURS = 48

/** Disputes the parties opened, oldest first, with a warning once one has waited too long. */
export function AdminDisputesPage() {
  const [status, setStatus] = useState<'' | 'open' | 'resolved'>('open')
  const disputes = useAdminDisputes(status)
  const rows = disputes.data?.pages.flatMap((p) => p.disputes) ?? []

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Disputes</h2>
      <p className="mt-1 text-slate-600">Issues buyers and sellers raised on a deal. Oldest first.</p>
      <div className="mt-4 flex gap-2" role="group" aria-label="Status">
        {(['open', 'resolved', ''] as const).map((s) => (
          <button
            key={s || 'all'}
            type="button"
            aria-pressed={status === s}
            onClick={() => setStatus(s)}
            className={`rounded-full border px-3 py-1 text-sm font-semibold ${status === s ? 'border-ink bg-ink text-white' : 'border-slate-300 hover:bg-white'}`}
          >
            {s === 'open' ? 'Open' : s === 'resolved' ? 'Resolved' : 'All'}
          </button>
        ))}
      </div>
      <section className="mt-6 overflow-x-auto rounded-2xl border border-slate-200 bg-white" aria-live="polite">
        {disputes.isPending ? (
          <p className="p-6 text-slate-500 animate-loading">Loading disputes…</p>
        ) : disputes.isLoadingError ? (
          <p role="alert" className="p-6 text-red-700">{disputes.error.message}</p>
        ) : rows.length === 0 ? (
          <p className="p-6 text-slate-600">{status === 'open' ? 'No open disputes.' : 'No disputes.'}</p>
        ) : (
          <table className="w-full text-left text-[15px]">
            <thead className="border-b border-slate-200 text-sm text-slate-500">
              <tr>
                <th className="px-4 py-3 font-medium">Deal</th>
                <th className="px-4 py-3 font-medium">Parties</th>
                <th className="px-4 py-3 font-medium">Amount</th>
                <th className="px-4 py-3 font-medium">Escrow</th>
                <th className="px-4 py-3 font-medium">Age</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((d) => <Row key={d.id} d={d} />)}
            </tbody>
          </table>
        )}
        {disputes.isFetchNextPageError && <p role="alert" className="p-3 text-center text-red-700">{disputes.error.message}</p>}
        {disputes.hasNextPage && (
          <div className="border-t border-slate-200 p-3 text-center">
            <button type="button" onClick={() => void disputes.fetchNextPage()} className="rounded-lg px-4 py-2 font-semibold text-brand-700 hover:bg-slate-50">
              Load more
            </button>
          </div>
        )}
      </section>
    </div>
  )
}

function ageHours(d: Pick<AdminDisputeRow, 'createdAt' | 'resolvedAt'>, now = new Date()): number {
  const end = d.resolvedAt ? new Date(d.resolvedAt) : now
  return Math.max(0, Math.floor((end.getTime() - new Date(d.createdAt).getTime()) / 3_600_000))
}

function Row({ d }: { d: AdminDisputeRow }) {
  const hours = ageHours(d)
  const overdue = d.status === 'open' && hours >= OLD_HOURS
  return (
    <tr className="border-b border-slate-100 last:border-0">
      <td className="px-4 py-3">
        <Link to={`/admin/disputes/${d.id}`} className="font-semibold text-brand-700 hover:text-brand-900">
          {d.listingName}
        </Link>
        <div className="text-sm text-slate-500">#{d.dealReference} · {d.dealStatus === 'disputed' ? `was ${d.statusBeforeDispute ?? 'unknown'}` : d.dealStatus}</div>
        <div className="max-w-sm truncate text-sm text-slate-600">{d.reason}</div>
      </td>
      <td className="px-4 py-3 text-sm">
        <div>Buyer: {d.buyer.displayName}</div>
        <div>Seller: {d.seller.displayName}</div>
      </td>
      <td className="px-4 py-3 font-mono">{money(d.amountCents, d.currency)}</td>
      <td className="px-4 py-3 text-sm">{d.escrowStatus ?? 'None'}</td>
      <td className="px-4 py-3 text-sm">
        {d.status === 'resolved' ? (
          <span className="text-slate-500">Resolved {d.resolvedAt ? shortDate(d.resolvedAt) : ''}</span>
        ) : (
          <span className={overdue ? 'font-semibold text-red-700' : ''}>
            {hours < 48 ? `${hours}h` : `${Math.floor(hours / 24)}d`}
            {overdue && ' · over 48h'}
          </span>
        )}
      </td>
    </tr>
  )
}
