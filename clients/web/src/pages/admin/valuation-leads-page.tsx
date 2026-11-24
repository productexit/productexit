import { useState } from 'react'
import { useValuationLeads } from '../../features/valuation/api'
import { longDate } from '../../lib/format'

const usd = (cents: number) =>
  new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 }).format(Math.round(cents / 100))

/** Admin: people who asked the public calculator for a report. */
export function AdminValuationLeadsPage() {
  const [offset, setOffset] = useState(0)
  const leads = useValuationLeads(offset)
  const total = leads.data?.total ?? 0

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Valuation leads</h2>
      <p className="mt-1 text-slate-600">Visitors who asked for the report. Only email people who ticked the marketing box for anything beyond it.</p>
      {leads.isPending && <p className="mt-6 text-slate-500">Loading…</p>}
      {leads.isError && (
        <p role="alert" className="mt-6 rounded-lg bg-red-50 p-3 text-sm text-red-700">
          {leads.error.message}
        </p>
      )}
      {leads.data && leads.data.leads.length === 0 && <p className="mt-6 text-slate-600">No leads yet.</p>}
      {leads.data && leads.data.leads.length > 0 && (
        <div className="mt-6 overflow-x-auto rounded-xl border border-slate-200 bg-white">
          <table className="w-full text-left text-[15px]">
            <thead className="bg-slate-50 text-sm text-slate-600">
              <tr>
                <th scope="col" className="px-4 py-3">Email</th>
                <th scope="col" className="px-4 py-3">Estimate</th>
                <th scope="col" className="px-4 py-3">MRR</th>
                <th scope="col" className="px-4 py-3">Marketing</th>
                <th scope="col" className="px-4 py-3">Joined</th>
                <th scope="col" className="px-4 py-3">Date</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {leads.data.leads.map((l) => (
                <tr key={l.id}>
                  <td className="px-4 py-3">{l.email}</td>
                  <td className="px-4 py-3 font-mono">
                    {usd(l.result.lowCents)}–{usd(l.result.highCents)}
                  </td>
                  <td className="px-4 py-3 font-mono">{usd(l.inputs.mrrCents)}</td>
                  <td className="px-4 py-3">{l.consentMarketing ? 'Opted in' : 'No'}</td>
                  <td className="px-4 py-3">{l.convertedUserId ? 'Signed up' : '—'}</td>
                  <td className="px-4 py-3">{longDate(l.createdAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className="mt-4 flex items-center gap-3 text-sm">
        <button type="button" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - 50))} className="rounded-lg border border-slate-300 px-3 py-1.5 font-semibold disabled:opacity-50">
          Newer
        </button>
        <button type="button" disabled={offset + 50 >= total} onClick={() => setOffset(offset + 50)} className="rounded-lg border border-slate-300 px-3 py-1.5 font-semibold disabled:opacity-50">
          Older
        </button>
        <span className="text-slate-500">{total} total</span>
      </div>
    </div>
  )
}
