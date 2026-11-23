import { useState } from 'react'
import { money, moneyCompact } from '../../lib/format'

type Point = { period: string; mrrCents: number }

const monthLabel = (period: string) =>
  new Date(`${period}T00:00:00`).toLocaleDateString('en-US', { month: 'short' })
const monthLong = (period: string) =>
  new Date(`${period}T00:00:00`).toLocaleDateString('en-US', { month: 'long', year: 'numeric' })

/**
 * Single-series MRR bars. Per the dataviz rules: no legend (the title names
 * the series), rounded data-ends on a baseline, a gap between bars, direct
 * labels only on the first and latest month, a tooltip on hover/focus for
 * every bar, and a table for screen readers.
 */
export function MrrChart({ points, currency }: { points: Point[]; currency: string }) {
  const [active, setActive] = useState<number | null>(null)
  const max = Math.max(1, ...points.map((p) => p.mrrCents))
  const last = points.length - 1

  return (
    <figure className="mt-6">
      <div className="relative flex h-56 items-end gap-[2px] border-b border-slate-200" aria-hidden="true">
        {points.map((p, i) => {
          const height = Math.max(2, (p.mrrCents / max) * 100)
          const labelled = i === 0 || i === last || i === active
          return (
            <div
              key={p.period}
              className="group relative flex h-full flex-1 flex-col items-center justify-end px-[3px] sm:px-2"
              onMouseEnter={() => setActive(i)}
              onMouseLeave={() => setActive(null)}
            >
              {labelled && (
                <span className="mb-1.5 font-mono text-[11px] whitespace-nowrap text-slate-600">
                  {moneyCompact(p.mrrCents, currency)}
                </span>
              )}
              <div
                className={`w-full rounded-t ${i === last ? 'bg-chart-current' : 'bg-chart-past'} ${
                  active === i ? 'opacity-80' : ''
                }`}
                style={{ height: `${height}%` }}
              />
              {active === i && (
                <div className="pointer-events-none absolute bottom-full left-1/2 z-10 mb-1 -translate-x-1/2 rounded-lg bg-ink px-3 py-2 text-xs whitespace-nowrap text-white shadow-lg">
                  <p className="text-slate-300">{monthLong(p.period)}</p>
                  <p className="font-mono font-semibold">{money(p.mrrCents, currency)} MRR</p>
                </div>
              )}
            </div>
          )
        })}
      </div>
      <div className="flex gap-[2px]" aria-hidden="true">
        {points.map((p) => (
          <span key={p.period} className="flex-1 pt-2 text-center text-xs text-slate-500">
            {monthLabel(p.period)}
          </span>
        ))}
      </div>
      <table className="sr-only">
        <caption>Monthly recurring revenue by month</caption>
        <thead>
          <tr>
            <th scope="col">Month</th>
            <th scope="col">MRR</th>
          </tr>
        </thead>
        <tbody>
          {points.map((p) => (
            <tr key={p.period}>
              <td>{monthLong(p.period)}</td>
              <td>{money(p.mrrCents, currency)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  )
}
