import { useState } from 'react'
import { Link } from 'react-router'
import { FormError } from '../../components/form'
import { BoostReportSection } from '../../features/boosts/report'
import { taskKindLabel } from '../../features/boosts/labels'
import { useBillingReport, useCompleteTask } from '../../features/promotions/api'
import type { BillingReport } from '../../features/promotions/schemas'
import { longDate } from '../../lib/format'
import { formatMoney } from '../../lib/money'

const money = (cents: number, currency: string) => formatMoney(cents, currency.toUpperCase())
const card = 'mt-6 rounded-2xl border border-slate-200 bg-white p-6'

/** What each product has earned, plan refunds owed, and follow-ups staff still owe sellers. */
export function AdminBillingReportPage() {
  const [boostDays, setBoostDays] = useState(30)
  const report = useBillingReport(boostDays)
  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Billing</h2>
      <p className="mt-1 text-slate-600">
        <Link to="/admin/billing/catalog" className="font-semibold text-brand-700 hover:text-brand-800">Catalog and entitlements</Link>
        {' '}is where you edit prices and grant free plans or features.
      </p>
      {report.isPending ? (
        <p className="mt-6 text-slate-500 animate-loading">Loading…</p>
      ) : report.isLoadingError ? (
        <p role="alert" className="mt-6 text-red-700">{report.error.message}</p>
      ) : (
        <>
          <Revenue rows={report.data.products} />
          <Refunds rows={report.data.refundsDue} />
          <Boosts report={report.data.boosts} days={boostDays} onDays={setBoostDays} />
          <Tasks tasks={report.data.tasks} />
        </>
      )}
    </div>
  )
}

function Boosts({ report, days, onDays }: { report: BillingReport['boosts']; days: number; onDays: (d: number) => void }) {
  return (
    <section className={card} aria-labelledby="billing-boosts-heading">
      <BoostReportSection report={report} days={days} onDays={onDays} headingId="billing-boosts-heading" />
    </section>
  )
}

function Revenue({ rows }: { rows: BillingReport['products'] }) {
  return (
    <section className={card}>
      <h3 className="text-xl font-bold">Revenue by product</h3>
      {rows.length === 0 ? (
        <p className="mt-3 text-slate-600">Nothing in the catalog yet.</p>
      ) : (
        <div className="mt-3 overflow-x-auto">
          <table className="w-full text-left text-[15px]">
            <thead className="text-sm text-slate-500">
              <tr>
                {['Product', 'Payments', 'Gross', 'Refunded', 'Net', 'Net, last 30 days', 'Free grants'].map((h) => (
                  <th key={h} scope="col" className="py-2 pr-4 font-medium">{h}</th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {rows.map((r) => (
                <tr key={`${r.productKey}-${r.currency}`}>
                  <th scope="row" className="py-2 pr-4 font-semibold">{r.productName}</th>
                  <td className="py-2 pr-4">{r.payments}</td>
                  <td className="py-2 pr-4 font-mono">{money(r.grossCents, r.currency)}</td>
                  <td className="py-2 pr-4 font-mono">{money(r.refundedCents, r.currency)}</td>
                  <td className="py-2 pr-4 font-mono">{money(r.netCents, r.currency)}</td>
                  <td className="py-2 pr-4 font-mono">{money(r.last30DaysCents, r.currency)}</td>
                  <td className="py-2">{r.activeGrants}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

function Refunds({ rows }: { rows: BillingReport['refundsDue'] }) {
  if (rows.length === 0) return null
  return (
    <section className={card}>
      <h3 className="text-xl font-bold">Plan refunds owed</h3>
      <p className="mt-1 text-sm text-slate-600">Removed for a platform fault. Refund each payment in Stripe; it leaves this list once Stripe confirms.</p>
      <ul className="mt-3 divide-y divide-slate-100">
        {rows.map((r) => (
          <li key={r.listingId} className="py-2">
            <Link to={`/admin/listings/${r.listingId}`} className="font-semibold text-brand-700">{r.listingName}</Link>
            {' '}· {r.plan} · {money(r.amountCents, r.currency)} · since {longDate(r.dueSince)} · <code className="text-sm">{r.paymentIntent}</code>
          </li>
        ))}
      </ul>
    </section>
  )
}

function Tasks({ tasks }: { tasks: BillingReport['tasks'] }) {
  return (
    <section className={card}>
      <h3 className="text-xl font-bold">Staff tasks</h3>
      <p className="mt-1 text-sm text-slate-600">Premium review calls, and the Ads Manager and Stripe steps boosts need.</p>
      {tasks.length === 0 ? (
        <p className="mt-3 text-slate-600">No tasks yet.</p>
      ) : (
        <ul className="mt-3 divide-y divide-slate-100">
          {tasks.map((t) => <TaskRow key={t.id} task={t} />)}
        </ul>
      )}
    </section>
  )
}

function TaskRow({ task }: { task: BillingReport['tasks'][number] }) {
  const complete = useCompleteTask()
  const [note, setNote] = useState('')
  return (
    <li className="py-3">
      <p>
        <span className="font-semibold">{taskKindLabel(task.kind)}:</span>{' '}
        {task.listingId ? (
          <Link to={`/admin/listings/${task.listingId}`} className="font-semibold text-brand-700">{task.listingName}</Link>
        ) : (
          <span className="font-semibold">No listing</span>
        )}
        {' '}· {task.sellerName} ({task.sellerEmail}) · opened {longDate(task.createdAt)}
        {task.boostId && (
          <>
            {' '}· <Link to={`/admin/boosts/${task.boostId}`} className="text-brand-700 underline">Open the boost</Link>
          </>
        )}
      </p>
      {task.detail && <p className="text-sm text-slate-600">{task.detail}</p>}
      {task.status === 'done' ? (
        <p className="text-sm text-slate-500">
          Done{task.completedAt && ` ${longDate(task.completedAt)}`}{task.note && `: ${task.note}`}
        </p>
      ) : (
        <form
          className="mt-2 flex flex-wrap gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            complete.mutate({ id: task.id, note })
          }}
        >
          <input
            aria-label={`Note for ${task.listingName}`}
            placeholder="Note (optional)"
            value={note}
            maxLength={2000}
            onChange={(e) => setNote(e.target.value)}
            className="min-w-0 flex-1 rounded-md border border-slate-300 px-3 py-1.5 text-sm"
          />
          <button type="submit" disabled={complete.isPending} className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60">
            Mark done
          </button>
        </form>
      )}
      <FormError error={complete.error} />
    </li>
  )
}
