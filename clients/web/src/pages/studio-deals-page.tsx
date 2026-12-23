import { Link } from 'react-router'
import { Stat } from '../components/stat'
import { money, shortDate } from '../lib/format'
import { useDeals } from '../features/deals/api'
import { dealStatusLabel, dealStatusTone, isDealActive } from '../features/deals/labels'
import type { DealSummary } from '../features/deals/schemas'

function DealRow({ deal: d }: { deal: DealSummary }) {
  return (
    <li>
      <Link to={`/deals/${d.id}`} className="-mx-3 flex flex-wrap items-center gap-x-6 gap-y-3 rounded-xl px-3 py-5 hover:bg-slate-50">
        <div className="min-w-0 flex-1 basis-60">
          <div className="flex flex-wrap items-center gap-2">
            <p className="text-lg font-semibold">{d.productName}</p>
            <span className={`rounded-full px-2.5 py-0.5 text-sm font-semibold ${dealStatusTone(d.status)}`}>{dealStatusLabel(d.status)}</span>
          </div>
          <p className="mt-0.5 text-sm text-slate-500">
            {d.reference} · sold to {d.counterpart.displayName} · opened {shortDate(d.createdAt)}
          </p>
        </div>
        <div className="w-44">
          <p className="text-sm text-slate-500">Sale price</p>
          <p className="font-mono text-lg">{money(d.amountCents, d.currency)}</p>
        </div>
        <span className="text-[15px] font-semibold text-brand-600">Deal room</span>
      </Link>
    </li>
  )
}

/** Studio → Deals & handovers: the seller's deals, from signatures to completed handover. */
export function StudioDealsPage() {
  const deals = useDeals()
  const selling = (deals.data ?? []).filter((d) => d.role === 'seller')
  const active = selling.filter((d) => isDealActive(d.status))
  const past = selling.filter((d) => !isDealActive(d.status))
  const completed = selling.filter((d) => d.status === 'completed')
  const count = (...statuses: DealSummary['status'][]) => active.filter((d) => statuses.includes(d.status)).length
  // Totals only add up within one currency, so each gets its own.
  const sold = new Map<string, number>()
  for (const d of completed) sold.set(d.currency, (sold.get(d.currency) ?? 0) + d.amountCents)
  const soldText = [...sold].map(([currency, cents]) => money(cents, currency)).join(' + ') || money(0)

  return (
    <div>
      <h1 className="font-display text-5xl">Deals & handovers</h1>
      <p className="mt-2 text-lg text-slate-600">
        Products you're selling, from signed agreements to a confirmed handover.{' '}
        <Link to="/deals" className="font-semibold text-brand-600 hover:text-brand-800">Buying something? See My deals.</Link>
      </p>

      {deals.isPending ? (
        <p className="mt-10 text-slate-500 animate-loading">Loading your deals…</p>
      ) : deals.isLoadingError ? (
        <p role="alert" className="mt-10 text-red-700">{deals.error.message}</p>
      ) : selling.length === 0 ? (
        <section className="mt-8 rounded-2xl border border-slate-200 bg-white p-7">
          <h2 className="text-2xl font-bold tracking-tight">No deals yet</h2>
          <p className="mt-2 text-slate-600">
            A deal room opens when you accept an <Link to="/studio/offers" className="font-semibold text-brand-600">offer</Link> or an auction closes.
          </p>
        </section>
      ) : (
        <>
          <dl className="mt-8 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <Stat label="LOI, agreements & funding" value={count('loi', 'due_diligence', 'awaiting_signatures', 'awaiting_funding')} />
            <Stat label="Handover & inspection" value={count('handover_in_progress', 'inspection', 'disputed')} />
            <Stat label="Completed" value={completed.length} />
            <Stat label="Sold" value={soldText} />
          </dl>

          <section aria-labelledby="active-deals" className="mt-8 rounded-2xl border border-slate-200 bg-white px-7 py-5">
            <h2 id="active-deals" className="text-2xl font-bold tracking-tight">In progress</h2>
            {active.length === 0 ? (
              <p className="mt-3 pb-2 text-slate-600">No deals in progress.</p>
            ) : (
              <ul className="divide-y divide-slate-200">
                {active.map((d) => <DealRow key={d.id} deal={d} />)}
              </ul>
            )}
          </section>

          {past.length > 0 && (
            <section aria-labelledby="past-deals" className="mt-6 rounded-2xl border border-slate-200 bg-white px-7 py-5">
              <h2 id="past-deals" className="text-2xl font-bold tracking-tight">Past</h2>
              <ul className="divide-y divide-slate-200">
                {past.map((d) => <DealRow key={d.id} deal={d} />)}
              </ul>
            </section>
          )}
        </>
      )}
    </div>
  )
}
