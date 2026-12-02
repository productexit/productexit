import { ShieldCheckIcon } from '../../components/icons'
import { formatCount, longDate, timeAgo } from '../../lib/format'
import type { VerifiedTraffic } from './schemas'

function sourceName(source: VerifiedTraffic['source']): string {
  switch (source) {
    case 'plausible':
      return 'Plausible'
    default: {
      const exhaustive: never = source
      return exhaustive
    }
  }
}

function monthLabel(iso: string): string {
  return new Date(iso).toLocaleDateString('en-US', { month: 'short', year: 'numeric', timeZone: 'UTC' })
}

/** Monthly visitors and pageviews imported from the seller's analytics. */
export function VerifiedTrafficCard({ traffic }: { traffic: VerifiedTraffic }) {
  const name = sourceName(traffic.source)
  // Newest first; the current month is partial unless the feed has stopped.
  const months = [...traffic.months].reverse().slice(0, 12)
  if (months.length === 0) return null
  const partial = traffic.verifiedUntil === null
  const lastFull = partial ? months[1] : months[0]
  const year = months.reduce((sum, m) => sum + m.visitors, 0)
  const peak = Math.max(1, ...months.map((m) => m.visitors))

  return (
    <section aria-labelledby="verified-traffic" className="rounded-2xl border border-slate-200 bg-white p-7">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id="verified-traffic" className="text-2xl font-bold tracking-tight">
          Traffic
        </h2>
        {traffic.verifiedUntil ? (
          <p className="text-sm font-medium text-slate-600">
            Verified by {name} until {longDate(traffic.verifiedUntil)}
          </p>
        ) : (
          <p className="flex items-center gap-1.5 text-sm font-medium text-brand-700">
            <ShieldCheckIcon className="size-4" /> Verified by {name}
            {traffic.syncedAt ? ` · synced ${timeAgo(traffic.syncedAt)}` : ''}
          </p>
        )}
      </div>
      <dl className="mt-5 grid grid-cols-2 gap-4 sm:grid-cols-3">
        {lastFull && (
          <>
            <div>
              <dt className="text-sm text-slate-500">Visitors, {monthLabel(lastFull.period)}</dt>
              <dd className="mt-1 font-mono text-2xl font-medium">{formatCount(lastFull.visitors)}</dd>
            </div>
            <div>
              <dt className="text-sm text-slate-500">Pageviews, {monthLabel(lastFull.period)}</dt>
              <dd className="mt-1 font-mono text-2xl font-medium">{formatCount(lastFull.pageviews)}</dd>
            </div>
          </>
        )}
        <div>
          <dt className="text-sm text-slate-500">Visitors, last {months.length} months</dt>
          <dd className="mt-1 font-mono text-2xl font-medium">{formatCount(year)}</dd>
        </div>
      </dl>
      <table className="mt-5 w-full text-sm">
        <caption className="sr-only">Monthly traffic, newest first</caption>
        <thead>
          <tr className="text-left text-slate-500">
            <th scope="col" className="py-1.5 font-medium">Month</th>
            <th scope="col" className="py-1.5 font-medium">Visitors</th>
            <th scope="col" className="hidden py-1.5 text-right font-medium sm:table-cell">Pageviews</th>
          </tr>
        </thead>
        <tbody>
          {months.map((m, i) => (
            <tr key={m.period} className="border-t border-slate-100">
              <th scope="row" className="py-1.5 pr-3 text-left font-normal whitespace-nowrap text-slate-600">
                {monthLabel(m.period)}
                {partial && i === 0 ? ' (so far)' : ''}
              </th>
              <td className="w-full py-1.5 pr-3">
                <span className="flex items-center gap-2">
                  <span className="h-2 rounded-full bg-brand-500" style={{ width: `${Math.max(2, (m.visitors / peak) * 100)}%`, maxWidth: '70%' }} aria-hidden="true" />
                  <span className="font-mono">{formatCount(m.visitors)}</span>
                </span>
              </td>
              <td className="hidden py-1.5 text-right font-mono sm:table-cell">{formatCount(m.pageviews)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}
