import { useId } from 'react'
import { formatCount, money } from '../../lib/format'
import { boostStatusLabel } from './labels'
import { boostStatusSchema, type BoostReport } from './schemas'

const periods = [7, 30, 90, 365]

/** The boost pilot's go/no-go numbers on /admin/billing. */
export function BoostReportSection({
  report,
  days,
  onDays,
  headingId,
}: {
  report: BoostReport
  days: number
  onDays: (days: number) => void
  headingId: string
}) {
  const selectId = useId()
  const currency = report.currency.toUpperCase() || 'USD'
  const m = (cents: number) => money(cents, currency)
  const answered = report.againYes + report.againNo
  const statuses = boostStatusSchema.options.filter((s) => (report.byStatus[s] ?? 0) > 0)
  const rows: [string, string][] = [
    ['Boosts sold', formatCount(report.sold)],
    ['Gross', m(report.grossCents)],
    ['Fee revenue (price − media budget)', m(report.feeRevenueCents)],
    ['Media budget', m(report.mediaBudgetCents)],
    ['Media spend', m(report.mediaSpendCents)],
    ['Refunds flagged', `${formatCount(report.refundsFlagged)} · ${m(report.refundFlaggedCents)}`],
    ['Refunds issued', `${formatCount(report.refundsIssued)} · ${m(report.refundIssuedCents)}`],
    ['Clicks', formatCount(report.clicks)],
    ['Paid listing views', formatCount(report.paidViews)],
    ['Cost per click', report.costPerClickCents === null ? '—' : m(report.costPerClickCents)],
    ['Cost per paid listing view', report.costPerPaidViewCents === null ? '—' : m(report.costPerPaidViewCents)],
    ['Sellers who boosted again', `${formatCount(report.repeatSellers)} of ${formatCount(report.sellers)}`],
    ['Would boost again', answered === 0 ? 'No answers yet' : `${formatCount(report.againYes)} yes, ${formatCount(report.againNo)} no`],
  ]
  return (
    <>
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h3 id={headingId} className="text-xl font-bold">Boosts</h3>
        <label htmlFor={selectId} className="text-sm text-slate-600">
          Period{' '}
          <select
            id={selectId}
            value={days}
            onChange={(e) => onDays(Number(e.target.value))}
            className="ml-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-sm"
          >
            {periods.map((d) => <option key={d} value={d}>Last {d} days</option>)}
          </select>
        </label>
      </div>
      <p className="mt-1 text-sm text-slate-600">Boosts bought in the last {report.periodDays} days. These are the pilot's go/no-go numbers.</p>
      <dl className="mt-3 grid gap-x-8 sm:grid-cols-2">
        {rows.map(([label, value]) => (
          <div key={label} className="flex justify-between gap-4 border-b border-slate-100 py-1.5 text-[15px]">
            <dt className="text-slate-600">{label}</dt>
            <dd className="font-mono font-semibold">{value}</dd>
          </div>
        ))}
      </dl>
      <h4 className="mt-4 text-sm font-semibold text-slate-700">By status</h4>
      {statuses.length === 0 ? (
        <p className="mt-1 text-sm text-slate-600">No boosts in this period.</p>
      ) : (
        <ul className="mt-1 flex flex-wrap gap-2 text-sm">
          {statuses.map((s) => (
            <li key={s} className="rounded-full bg-slate-100 px-3 py-1">
              {boostStatusLabel(s)}: <span className="font-semibold">{formatCount(report.byStatus[s] ?? 0)}</span>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
