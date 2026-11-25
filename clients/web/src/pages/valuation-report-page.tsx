import { Link, useParams } from 'react-router'
import { FormError } from '../components/form'
import { useValuationReport } from '../features/addons/api'
import { longDate, money, percentFromBps } from '../lib/format'

/** Studio → valuation report: a frozen snapshot, printable from the browser. */
export function ValuationReportPage() {
  const { productId = '' } = useParams()
  const report = useValuationReport(productId)

  if (report.isPending) return <p className="p-8 text-slate-600">Loading…</p>
  if (report.error) {
    return (
      <div className="mx-auto max-w-2xl space-y-4 p-8">
        <FormError error={report.error} />
        <Link to="/studio" className="text-sm font-semibold text-brand-700">Back to Studio</Link>
      </div>
    )
  }
  const r = report.data
  const p = r.payload

  return (
    <article className="report mx-auto max-w-4xl space-y-10 px-6 py-10 print:max-w-none print:px-0 print:py-0">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-3xl font-bold">Valuation report</h1>
          <p className="mt-1 text-sm text-slate-600">Made {longDate(r.createdAt)} · model {p.modelVersion}</p>
        </div>
        <button type="button" onClick={() => window.print()} className="rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold print:hidden">
          Print or save as PDF
        </button>
      </header>

      <section aria-labelledby="range-heading" className="space-y-3">
        <h2 id="range-heading" className="text-xl font-bold">Estimated range</h2>
        <p className="text-sm text-slate-600">
          {p.revenueVerified ? 'Based on verified revenue.' : 'Based on self-reported figures. Connect a revenue source to verify them.'}
        </p>
        <dl className="grid grid-cols-3 gap-4 text-center">
          <Range label="Low" cents={p.lowCents} />
          <Range label="Middle" cents={p.midCents} strong />
          <Range label="High" cents={p.highCents} />
        </dl>
        <p className="text-sm text-slate-600">About {p.multipleRevenue.toFixed(1)}× annual revenue at the middle.</p>
        {p.factors.length > 0 && (
          <ul className="list-disc space-y-1 pl-5 text-sm text-slate-700">
            {p.factors.map((f) => (
              <li key={f.label}>
                {f.label}: {f.delta > 0 ? '+' : ''}
                {f.delta.toFixed(1)}×
              </li>
            ))}
          </ul>
        )}
      </section>

      <section aria-labelledby="sens-heading" className="space-y-3">
        <h2 id="sens-heading" className="text-xl font-bold">Sensitivity</h2>
        <p className="text-sm text-slate-600">The middle value at each growth rate and monthly churn.</p>
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-slate-500">
                <th className="py-2 pr-4 font-medium">Growth ↓ · churn →</th>
                {p.sensitivity.churnBps.map((c) => (
                  <th key={c} className="py-2 pr-4 font-medium">{percentFromBps(c)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {p.sensitivity.growthBps.map((g, i) => (
                <tr key={g} className="border-t border-slate-200">
                  <td className="py-2 pr-4 font-medium">{percentFromBps(g)}</td>
                  {(p.sensitivity.midCents[i] ?? []).map((cents, j) => (
                    <td key={j} className="py-2 pr-4">{money(cents)}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section aria-labelledby="comps-heading" className="space-y-3">
        <h2 id="comps-heading" className="text-xl font-bold">Comparable sales</h2>
        {p.comparables.length === 0 ? (
          <p className="text-sm text-slate-600">No completed sales in this category within half to twice this price yet.</p>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-slate-500">
                <th className="py-2 font-medium">Completed</th>
                <th className="py-2 font-medium">Stage</th>
                <th className="py-2 font-medium">Price</th>
              </tr>
            </thead>
            <tbody>
              {p.comparables.map((c, i) => (
                <tr key={i} className="border-t border-slate-200">
                  <td className="py-2">{longDate(c.completedOn)}</td>
                  <td className="py-2">{c.stage === 'post_revenue' ? 'Post-revenue' : 'Pre-revenue'}</td>
                  <td className="py-2">{money(c.priceCents, c.currency)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <p className="text-xs text-slate-500">Sales are shown by price and date only. No names are included.</p>
      </section>

      <section aria-labelledby="rec-heading" className="space-y-3">
        <h2 id="rec-heading" className="text-xl font-bold">Recommendations</h2>
        <ul className="list-disc space-y-2 pl-5 text-slate-700">
          {p.recommendations.map((t) => (
            <li key={t}>{t}</li>
          ))}
        </ul>
      </section>

      <footer className="border-t border-slate-200 pt-4 text-xs text-slate-500">{p.disclaimer}</footer>
    </article>
  )
}

function Range({ label, cents, strong = false }: { label: string; cents: number; strong?: boolean }) {
  return (
    <div className={`rounded-xl border p-4 ${strong ? 'border-ink' : 'border-slate-200'}`}>
      <dt className="text-sm text-slate-600">{label}</dt>
      <dd className={`mt-1 ${strong ? 'text-2xl font-bold' : 'text-xl font-semibold'}`}>{money(cents)}</dd>
    </div>
  )
}
