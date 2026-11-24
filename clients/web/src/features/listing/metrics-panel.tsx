import { defs, formatMetric, metricSourceLabel, sourceHelp } from './metric-labels'
import type { SaaSMetric } from './schemas'

const badgeClass: Record<SaaSMetric['source'], string> = {
  verified: 'bg-brand-50 text-brand-700',
  partial: 'bg-amber-50 text-amber-800',
  self_reported: 'bg-slate-100 text-slate-600',
}

/** Derived SaaS ratios. Metrics without enough data are simply absent, never shown as zero. */
export function MetricsPanel({ metrics, currency }: { metrics: SaaSMetric[]; currency: string }) {
  if (metrics.length === 0) return null
  return (
    <section aria-labelledby="saas-metrics-title" className="rounded-2xl border border-slate-200 bg-white p-6 sm:p-8">
      <h2 id="saas-metrics-title" className="text-2xl font-bold tracking-tight">
        Metrics
      </h2>
      <p className="mt-1 text-sm text-slate-600">Computed the same way on every listing. Hover a name for its definition.</p>
      <dl className="mt-5 grid gap-x-8 gap-y-5 sm:grid-cols-2 lg:grid-cols-3">
        {metrics.map((m) => (
          <div key={m.key}>
            <dt className="text-sm text-slate-600">
              <span title={defs[m.key].definition} className="cursor-help border-b border-dotted border-slate-400">
                {defs[m.key].label}
              </span>
              <span className="sr-only">. {defs[m.key].definition}</span>
            </dt>
            <dd className="mt-1 flex flex-wrap items-center gap-2">
              <span className="font-mono text-xl font-semibold">{formatMetric(m, currency)}</span>
              <span title={sourceHelp(m.source)} className={`rounded-full px-2 py-0.5 text-xs font-semibold ${badgeClass[m.source]}`}>
                {metricSourceLabel(m.source)}
              </span>
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
