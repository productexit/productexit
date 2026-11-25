import { Link } from 'react-router'

/** Studio: the valuation report, included with the Plus and Premium plans or bought on its own. */
export function ValuationReportCard({ productId }: { productId: string }) {
  return (
    <section aria-labelledby="valuation-card-heading" className="space-y-3 rounded-2xl border border-slate-200 bg-white p-6">
      <h2 id="valuation-card-heading" className="text-lg font-bold">Valuation report</h2>
      <p className="text-sm text-slate-600">
        A detailed valuation from your metrics: comparable sales, a sensitivity table and recommendations. Included with the Plus and
        Premium plans.
      </p>
      <Link to={`/studio/listings/${productId}/valuation-report`} className="inline-block text-sm font-semibold text-brand-700">
        Open the report
      </Link>
    </section>
  )
}
