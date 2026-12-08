import { useState } from 'react'
import { money, moneyCompact } from '../../lib/format'
import type { MrrPoint } from './schemas'

const monthLabel = (period: string) =>
  new Date(`${period}T00:00:00`).toLocaleDateString('en-US', { month: 'short' })
const monthLong = (period: string) =>
  new Date(`${period}T00:00:00`).toLocaleDateString('en-US', { month: 'long', year: 'numeric' })

type View = 'mrr' | 'movement' | 'profit'

const viewLabels: Record<View, string> = { mrr: 'MRR', movement: 'MRR movement', profit: 'Revenue, costs and profit' }

/** Self-reported months are hatched so they differ from verified ones by pattern, not only by shade. */
const hatch = {
  backgroundImage: 'repeating-linear-gradient(135deg, rgba(255,255,255,0.55) 0 3px, transparent 3px 6px)',
}

function hasMovement(p: MrrPoint) {
  return p.newMrrCents !== null || p.expansionMrrCents !== null || p.contractionMrrCents !== null || p.churnedMrrCents !== null
}

/**
 * MRR charts. Per the dataviz rules: direct labels only where they help, rounded
 * data-ends on a baseline, a gap between bars, a tooltip on hover for every bar,
 * a legend only where there are several series, and a table for screen readers.
 * Months a connector supplied are solid; self-reported months are hatched.
 */
export function MrrChart({
  points,
  currency,
  monthlyCostsCents = null,
}: {
  points: MrrPoint[]
  currency: string
  monthlyCostsCents?: number | null
}) {
  const movementPoints = points.filter(hasMovement)
  const canMovement = movementPoints.length >= 2
  const canProfit = monthlyCostsCents !== null && points.some((p) => p.revenueCents > 0)
  const views: View[] = ['mrr', ...(canMovement ? (['movement'] as const) : []), ...(canProfit ? (['profit'] as const) : [])]
  const [chosen, setView] = useState<View>('mrr')
  const view = views.includes(chosen) ? chosen : 'mrr'
  const mixed = points.some((p) => p.verified) && points.some((p) => !p.verified)

  return (
    <figure className="mt-6">
      {views.length > 1 && (
        <div role="group" aria-label="Chart view" className="mb-4 flex flex-wrap gap-2">
          {views.map((v) => (
            <button
              key={v}
              type="button"
              aria-pressed={view === v}
              onClick={() => setView(v)}
              className={`rounded-lg border px-3 py-1.5 text-sm font-medium transition ${
                view === v ? 'border-ink bg-ink text-white' : 'border-slate-300 bg-white text-ink hover:border-slate-400'
              }`}
            >
              {viewLabels[v]}
            </button>
          ))}
        </div>
      )}
      {view === 'mrr' && <MrrBars points={points} currency={currency} />}
      {view === 'movement' && <MovementBars points={movementPoints} currency={currency} />}
      {view === 'profit' && <ProfitBars points={points} currency={currency} monthlyCostsCents={monthlyCostsCents ?? 0} />}
      {view === 'mrr' && mixed && (
        <p className="mt-3 flex flex-wrap items-center gap-x-5 gap-y-1 text-xs text-slate-600">
          <span className="flex items-center gap-1.5">
            <span className="inline-block size-3 rounded-sm bg-chart-past" /> Verified by the connected source
          </span>
          <span className="flex items-center gap-1.5">
            <span className="inline-block size-3 rounded-sm bg-chart-past" style={hatch} /> Self-reported
          </span>
        </p>
      )}
    </figure>
  )
}

function MonthAxis({ periods }: { periods: string[] }) {
  return (
    <div className="flex gap-[2px]" aria-hidden="true">
      {periods.map((p) => (
        <span key={p} className="flex-1 pt-2 text-center text-xs text-slate-500">
          {monthLabel(p)}
        </span>
      ))}
    </div>
  )
}

function Tooltip({ children }: { children: React.ReactNode }) {
  return (
    <div className="pointer-events-none absolute bottom-full left-1/2 z-10 mb-1 -translate-x-1/2 rounded-lg bg-ink px-3 py-2 text-xs whitespace-nowrap text-white shadow-lg">
      {children}
    </div>
  )
}

function MrrBars({ points, currency }: { points: MrrPoint[]; currency: string }) {
  const [active, setActive] = useState<number | null>(null)
  const max = Math.max(1, ...points.map((p) => p.mrrCents))
  const last = points.length - 1

  return (
    <>
      <div className="relative flex h-56 items-end gap-[2px] border-b border-slate-200" aria-hidden="true">
        {points.map((p, i) => {
          const height = Math.max(2, (p.mrrCents / max) * 100)
          const labelled = i === 0 || i === last || i === active
          return (
            // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- hover tooltip inside an aria-hidden chart; the sr-only table below carries the data
            <div
              key={p.period}
              className="group relative flex h-full flex-1 flex-col items-center justify-end px-[3px] sm:px-2"
              onMouseEnter={() => setActive(i)}
              onMouseLeave={() => setActive(null)}
            >
              {labelled && (
                <span className="mb-1.5 font-mono text-[11px] whitespace-nowrap text-slate-600">{moneyCompact(p.mrrCents, currency)}</span>
              )}
              <div
                className={`w-full rounded-t ${i === last ? 'bg-chart-current' : 'bg-chart-past'} ${active === i ? 'opacity-80' : ''}`}
                style={{ height: `${height}%`, ...(p.verified ? {} : hatch) }}
              />
              {active === i && (
                <Tooltip>
                  <p className="text-slate-300">{monthLong(p.period)}</p>
                  <p className="font-mono font-semibold">{money(p.mrrCents, currency)} MRR</p>
                  <p className="text-slate-300">{p.verified ? 'Verified by the connected source' : 'Self-reported'}</p>
                </Tooltip>
              )}
            </div>
          )
        })}
      </div>
      <MonthAxis periods={points.map((p) => p.period)} />
      <table className="sr-only">
        <caption>Monthly recurring revenue by month</caption>
        <thead>
          <tr>
            <th scope="col">Month</th>
            <th scope="col">MRR</th>
            <th scope="col">Source</th>
          </tr>
        </thead>
        <tbody>
          {points.map((p) => (
            <tr key={p.period}>
              <td>{monthLong(p.period)}</td>
              <td>{money(p.mrrCents, currency)}</td>
              <td>{p.verified ? 'Verified' : 'Self-reported'}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  )
}

const movementSeries = [
  { key: 'newMrrCents', label: 'New', color: '#5b2fe0', sign: 1 },
  { key: 'expansionMrrCents', label: 'Expansion', color: '#8f77f2', sign: 1 },
  { key: 'contractionMrrCents', label: 'Contraction', color: '#d97706', sign: -1 },
  { key: 'churnedMrrCents', label: 'Churned', color: '#b91c1c', sign: -1 },
] as const

/** New and expansion MRR stack above the baseline; contraction and churn stack below it. */
function MovementBars({ points, currency }: { points: MrrPoint[]; currency: string }) {
  const [active, setActive] = useState<number | null>(null)
  const up = (p: MrrPoint) => (p.newMrrCents ?? 0) + (p.expansionMrrCents ?? 0)
  const down = (p: MrrPoint) => (p.contractionMrrCents ?? 0) + (p.churnedMrrCents ?? 0)
  const maxUp = Math.max(1, ...points.map(up))
  const maxDown = Math.max(1, ...points.map(down))
  const total = maxUp + maxDown
  const upShare = (maxUp / total) * 100

  return (
    <>
      <div className="relative flex h-56 gap-[2px]" aria-hidden="true">
        {points.map((p, i) => (
          // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- hover tooltip inside an aria-hidden chart; the sr-only table below carries the data
          <div
            key={p.period}
            className="relative flex h-full flex-1 flex-col px-[3px] sm:px-2"
            onMouseEnter={() => setActive(i)}
            onMouseLeave={() => setActive(null)}
          >
            <div className="flex flex-col-reverse justify-start" style={{ height: `${upShare}%` }}>
              {movementSeries
                .filter((s) => s.sign === 1)
                .map((s) => (
                  <div key={s.key} style={{ height: `${((p[s.key] ?? 0) / maxUp) * 100}%`, background: s.color }} className="w-full first:rounded-b-none last:rounded-t" />
                ))}
            </div>
            <div className="border-t border-slate-300" />
            <div className="flex flex-col justify-start" style={{ height: `${100 - upShare}%` }}>
              {movementSeries
                .filter((s) => s.sign === -1)
                .map((s) => (
                  <div key={s.key} style={{ height: `${((p[s.key] ?? 0) / maxDown) * 100}%`, background: s.color }} className="w-full last:rounded-b" />
                ))}
            </div>
            {active === i && (
              <Tooltip>
                <p className="text-slate-300">{monthLong(p.period)}</p>
                {movementSeries.map((s) => (
                  <p key={s.key} className="font-mono">
                    {s.label}: {p[s.key] === null ? 'n/a' : `${s.sign < 0 ? '-' : '+'}${money(p[s.key] ?? 0, currency)}`}
                  </p>
                ))}
              </Tooltip>
            )}
          </div>
        ))}
      </div>
      <MonthAxis periods={points.map((p) => p.period)} />
      <ul className="mt-3 flex flex-wrap gap-x-5 gap-y-1 text-xs text-slate-600" aria-label="Legend">
        {movementSeries.map((s) => (
          <li key={s.key} className="flex items-center gap-1.5">
            <span className="inline-block size-3 rounded-sm" style={{ background: s.color }} /> {s.label}
          </li>
        ))}
      </ul>
      <table className="sr-only">
        <caption>MRR movement by month</caption>
        <thead>
          <tr>
            <th scope="col">Month</th>
            {movementSeries.map((s) => (
              <th key={s.key} scope="col">
                {s.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {points.map((p) => (
            <tr key={p.period}>
              <td>{monthLong(p.period)}</td>
              {movementSeries.map((s) => (
                <td key={s.key}>{p[s.key] === null ? 'n/a' : money(p[s.key] ?? 0, currency)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </>
  )
}

/** Revenue, the (flat) monthly running costs, and the profit left over, side by side for each month. */
function ProfitBars({ points, currency, monthlyCostsCents }: { points: MrrPoint[]; currency: string; monthlyCostsCents: number }) {
  const [active, setActive] = useState<number | null>(null)
  const rows = points.map((p) => ({ p, revenue: p.revenueCents, costs: monthlyCostsCents, profit: p.revenueCents - monthlyCostsCents }))
  const max = Math.max(1, ...rows.flatMap((r) => [r.revenue, r.costs, Math.max(0, r.profit)]))
  const bars = [
    { key: 'revenue', label: 'Revenue', color: '#5b2fe0' },
    { key: 'costs', label: 'Costs', color: '#94a3b8' },
    { key: 'profit', label: 'Profit', color: '#047857' },
  ] as const

  return (
    <>
      <div className="relative flex h-56 items-end gap-[2px] border-b border-slate-200" aria-hidden="true">
        {rows.map((r, i) => (
          // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- hover tooltip inside an aria-hidden chart; the sr-only table below carries the data
          <div
            key={r.p.period}
            className="relative flex h-full flex-1 items-end justify-center gap-[1px] px-[2px] sm:px-1"
            onMouseEnter={() => setActive(i)}
            onMouseLeave={() => setActive(null)}
          >
            {bars.map((b) => (
              <div key={b.key} className="w-full rounded-t" style={{ height: `${Math.max(1, (Math.max(0, r[b.key]) / max) * 100)}%`, background: b.color }} />
            ))}
            {active === i && (
              <Tooltip>
                <p className="text-slate-300">{monthLong(r.p.period)}</p>
                {bars.map((b) => (
                  <p key={b.key} className="font-mono">
                    {b.label}: {money(r[b.key], currency)}
                  </p>
                ))}
              </Tooltip>
            )}
          </div>
        ))}
      </div>
      <MonthAxis periods={rows.map((r) => r.p.period)} />
      <ul className="mt-3 flex flex-wrap gap-x-5 gap-y-1 text-xs text-slate-600" aria-label="Legend">
        {bars.map((b) => (
          <li key={b.key} className="flex items-center gap-1.5">
            <span className="inline-block size-3 rounded-sm" style={{ background: b.color }} /> {b.label}
          </li>
        ))}
      </ul>
      <p className="mt-2 text-xs text-slate-500">Costs are the seller&rsquo;s stated monthly running costs, the same every month.</p>
      <table className="sr-only">
        <caption>Revenue, costs and profit by month</caption>
        <thead>
          <tr>
            <th scope="col">Month</th>
            <th scope="col">Revenue</th>
            <th scope="col">Costs</th>
            <th scope="col">Profit</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.p.period}>
              <td>{monthLong(r.p.period)}</td>
              <td>{money(r.revenue, currency)}</td>
              <td>{money(r.costs, currency)}</td>
              <td>{money(r.profit, currency)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  )
}
