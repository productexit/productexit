import { useState, type ReactNode } from 'react'

export type DailyBar = {
  /** YYYY-MM-DD */
  day: string
  value: number
  /** Part of value drawn on top in the second colour (AI agent views, say). */
  overlay?: number
}

const shortDay = (day: string) =>
  day ? new Date(`${day}T00:00:00`).toLocaleDateString('en-US', { month: 'short', day: 'numeric' }) : ''

/**
 * One bar per day, the last day in the stronger colour. The first and last day
 * are labelled with the peak between them; hovering shows `tooltip`. The chart
 * is hidden from screen readers, which read the table (`caption`, `columns`
 * after "Day", `cells` per day) instead.
 */
export function DailyBarChart({
  bars,
  tooltip,
  caption,
  columns,
  cells,
  peak,
  legend,
}: {
  bars: DailyBar[]
  tooltip: (i: number) => ReactNode
  caption: string
  columns: string[]
  cells: (i: number) => (string | number)[]
  peak: (max: number) => string
  legend?: ReactNode
}) {
  const [active, setActive] = useState<number | null>(null)
  const max = Math.max(1, ...bars.map((d) => d.value))
  const last = bars.length - 1
  return (
    <figure className="mt-5">
      {legend}
      <div className="relative flex h-48 items-end gap-px border-b border-slate-200" aria-hidden="true">
        {bars.map((d, i) => (
          // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- hover tooltip inside an aria-hidden chart; the sr-only table below carries the data
          <div
            key={d.day}
            className="relative flex h-full flex-1 items-end"
            onMouseEnter={() => setActive(i)}
            onMouseLeave={() => setActive(null)}
          >
            <div
              className={`flex w-full flex-col overflow-hidden rounded-t ${i === last ? 'bg-chart-current' : 'bg-chart-past'} ${active === i ? 'opacity-80' : ''}`}
              style={{ height: `${Math.max(d.value > 0 ? 3 : 1, (d.value / max) * 100)}%` }}
            >
              {d.overlay !== undefined && d.overlay > 0 && d.value > 0 && (
                <div className="w-full bg-chart-agent" style={{ height: `${(d.overlay / d.value) * 100}%` }} />
              )}
            </div>
            {active === i && (
              <div className="pointer-events-none absolute bottom-full left-1/2 z-10 mb-1 -translate-x-1/2 rounded-lg bg-ink px-3 py-2 text-xs whitespace-nowrap text-white shadow-lg">
                <p className="text-slate-300">{shortDay(d.day)}</p>
                {tooltip(i)}
              </div>
            )}
          </div>
        ))}
      </div>
      <div className="flex justify-between pt-2 text-xs text-slate-500" aria-hidden="true">
        <span>{shortDay(bars[0]?.day ?? '')}</span>
        <span>{peak(max)}</span>
        <span>{shortDay(bars[last]?.day ?? '')}</span>
      </div>
      <table className="sr-only">
        <caption>{caption}</caption>
        <thead>
          <tr>
            <th scope="col">Day</th>
            {columns.map((c) => <th key={c} scope="col">{c}</th>)}
          </tr>
        </thead>
        <tbody>
          {bars.map((d, i) => (
            <tr key={d.day}>
              <td>{shortDay(d.day)}</td>
              {cells(i).map((c, j) => <td key={columns[j] ?? j}>{c}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  )
}
