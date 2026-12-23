import { useState } from 'react'
import { kpiWindowSchema, useAdminKpis, type KpiMoney, type KpiWindow } from '../../features/admin/kpis-api'
import { formatMoney } from '../../lib/money'

const card = 'rounded-2xl border border-slate-200 bg-white p-6'
const windows: KpiWindow[] = ['7d', '30d', '90d']

function Tile({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className={card}>
      <p className="text-sm text-slate-500">{label}</p>
      <p className="mt-1 text-3xl font-bold tracking-tight">{value}</p>
      {hint && <p className="mt-1 text-sm text-slate-500">{hint}</p>}
    </div>
  )
}

function MoneyTable({ title, rows }: { title: string; rows: KpiMoney[] }) {
  return (
    <section className={card}>
      <h3 className="text-lg font-bold">{title}</h3>
      {rows.length === 0 ? (
        <p className="mt-2 text-slate-600">None in this window.</p>
      ) : (
        <table className="mt-2 w-full text-left text-[15px]">
          <thead className="text-sm text-slate-500">
            <tr>
              <th scope="col" className="py-1 font-medium">Currency</th>
              <th scope="col" className="py-1 font-medium">Count</th>
              <th scope="col" className="py-1 font-medium">Total</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {rows.map((r) => (
              <tr key={r.currency}>
                <th scope="row" className="py-1 font-semibold">{r.currency}</th>
                <td className="py-1">{r.count}</td>
                <td className="py-1 font-mono">{formatMoney(r.amountCents, r.currency)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}

function CountTable({ title, rows }: { title: string; rows: { status: string; count: number }[] }) {
  return (
    <section className={card}>
      <h3 className="text-lg font-bold">{title}</h3>
      <table className="mt-2 w-full text-left text-[15px]">
        <tbody className="divide-y divide-slate-100">
          {rows.map((r) => (
            <tr key={r.status}>
              <th scope="row" className="py-1 font-medium">{r.status.replaceAll('_', ' ')}</th>
              <td className="py-1 text-right font-mono">{r.count}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}

function age(seconds: number | null): string {
  if (seconds === null) return 'none waiting'
  if (seconds < 120) return `${seconds}s`
  if (seconds < 7200) return `${Math.round(seconds / 60)} min`
  return `${Math.round(seconds / 3600)} h`
}

/** Platform numbers in one place: people, listings, deals, money per currency, and queue health. */
export function AdminKpisPage() {
  const [window, setWindow] = useState<KpiWindow>('30d')
  const kpis = useAdminKpis(window)
  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-3xl font-bold tracking-tight">KPIs</h2>
        <label className="text-sm text-slate-600">
          Window{' '}
          <select
            value={window}
            onChange={(e) => setWindow(kpiWindowSchema.parse(e.target.value))}
            className="ml-1 rounded-lg border border-slate-300 bg-white px-2 py-1"
          >
            {windows.map((w) => <option key={w} value={w}>Last {w.replace('d', ' days')}</option>)}
          </select>
        </label>
      </div>
      <p className="mt-1 text-slate-600">Money is shown per currency and is never added across currencies.</p>
      {kpis.isPending ? (
        <p className="mt-6 text-slate-500 animate-loading">Loading…</p>
      ) : kpis.isLoadingError ? (
        <p role="alert" className="mt-6 text-red-700">{kpis.error.message}</p>
      ) : (
        <div className="mt-6 space-y-6">
          <div className="grid gap-4 sm:grid-cols-3">
            <Tile label={`Signups, last ${window.replace('d', ' days')}`} value={String(kpis.data.users.signups)} />
            <Tile label="Total users" value={String(kpis.data.users.total)} />
            <Tile
              label="Email verified"
              value={kpis.data.users.total === 0 ? 'n/a' : `${Math.round((kpis.data.users.verified / kpis.data.users.total) * 100)}%`}
              hint={`${kpis.data.users.verified} of ${kpis.data.users.total}`}
            />
          </div>
          <div className="grid gap-4 lg:grid-cols-2">
            <MoneyTable title="GMV (deals completed)" rows={kpis.data.gmv} />
            <MoneyTable title="Escrow secured" rows={kpis.data.escrowSecured} />
            <MoneyTable title="Success-fee revenue (completed deals)" rows={kpis.data.successFees} />
            <MoneyTable title="Billing revenue (purchases paid)" rows={kpis.data.billingRevenue} />
          </div>
          <div className="grid gap-4 lg:grid-cols-2">
            <CountTable title="Listings by status" rows={kpis.data.listingsByStatus} />
            <CountTable title="Deals by stage" rows={kpis.data.dealsByStatus} />
          </div>
          <div className="grid gap-4 lg:grid-cols-2">
            <section className={card}>
              <h3 className="text-lg font-bold">Email outbox</h3>
              <dl className="mt-2 grid grid-cols-3 gap-2">
                <div><dt className="text-sm text-slate-500">Failed</dt><dd className="text-2xl font-bold">{kpis.data.outbox.failed}</dd></div>
                <div><dt className="text-sm text-slate-500">Pending</dt><dd className="text-2xl font-bold">{kpis.data.outbox.pending}</dd></div>
                <div><dt className="text-sm text-slate-500">Oldest pending</dt><dd className="text-2xl font-bold">{age(kpis.data.outbox.oldestPendingSeconds)}</dd></div>
              </dl>
            </section>
            <CountTable
              title="Staff queues"
              rows={[
                { status: 'pending review', count: kpis.data.queues.pendingReview },
                { status: 'open flags', count: kpis.data.queues.openFlags },
                { status: 'open disputes', count: kpis.data.queues.openDisputes },
                { status: 'message reports', count: kpis.data.queues.openReports },
                { status: 'review reports', count: kpis.data.queues.openReviewReports },
              ]}
            />
          </div>
        </div>
      )}
    </div>
  )
}
