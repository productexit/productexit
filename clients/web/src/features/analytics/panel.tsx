import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { formatCount, money } from '../../lib/format'
import { useListingAnalytics, type AnalyticsRange, type ListingAnalytics, type ViewSource } from './api'

const ranges: AnalyticsRange[] = [7, 30, 90]

function sourceLabel(source: ViewSource): string {
  switch (source) {
    case 'search':
      return 'Search engines'
    case 'direct':
      return 'Direct'
    case 'social':
      return 'Social'
    case 'email_alert':
      return 'Email alerts'
    case 'internal':
      return 'Product Exit (browsing)'
    case 'other':
      return 'Other sites'
    case 'ai_agent':
      return 'AI agents'
    case 'paid':
      return 'Boost (paid)'
    default: {
      const exhaustive: never = source
      return exhaustive
    }
  }
}

const percent = (fraction: number | null) =>
  fraction === null ? '—' : new Intl.NumberFormat('en-US', { style: 'percent', maximumFractionDigits: 1 }).format(fraction)

const shortDay = (day: string) =>
  new Date(`${day}T00:00:00`).toLocaleDateString('en-US', { month: 'short', day: 'numeric' })

function Card({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 className="text-xl font-bold tracking-tight">{title}</h2>
      {children}
    </section>
  )
}

function Tile({ label, value, detail }: { label: string; value: string; detail?: string }) {
  return (
    <div className="rounded-xl border border-slate-200 bg-white px-5 py-4">
      <p className="text-sm text-slate-500">{label}</p>
      <p className="mt-1 font-mono text-3xl font-semibold">{value}</p>
      {detail && <p className="mt-0.5 text-sm text-slate-500">{detail}</p>}
    </div>
  )
}

/** Views per day as stacked bars (people below, AI agents on top); the first and last day are labelled; a table is there for screen readers. */
function ViewsChart({ series }: { series: ListingAnalytics['series'] }) {
  const [active, setActive] = useState<number | null>(null)
  const max = Math.max(1, ...series.map((d) => d.views))
  const last = series.length - 1
  const anyAgents = series.some((d) => d.agentViews > 0)
  return (
    <figure className="mt-5">
      {anyAgents && (
        <div className="mb-3 flex gap-4 text-xs text-slate-600" aria-hidden="true">
          <span className="flex items-center gap-1.5"><span className="size-2.5 rounded-sm bg-chart-past" />People</span>
          <span className="flex items-center gap-1.5"><span className="size-2.5 rounded-sm bg-chart-agent" />AI agents</span>
        </div>
      )}
      <div className="relative flex h-48 items-end gap-px border-b border-slate-200" aria-hidden="true">
        {series.map((d, i) => (
          // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- hover tooltip inside an aria-hidden chart; the sr-only table below carries the data
          <div
            key={d.day}
            className="relative flex h-full flex-1 items-end"
            onMouseEnter={() => setActive(i)}
            onMouseLeave={() => setActive(null)}
          >
            <div
              className={`flex w-full flex-col overflow-hidden rounded-t ${i === last ? 'bg-chart-current' : 'bg-chart-past'} ${active === i ? 'opacity-80' : ''}`}
              style={{ height: `${Math.max(d.views > 0 ? 3 : 1, (d.views / max) * 100)}%` }}
            >
              {d.agentViews > 0 && <div className="w-full bg-chart-agent" style={{ height: `${(d.agentViews / d.views) * 100}%` }} />}
            </div>
            {active === i && (
              <div className="pointer-events-none absolute bottom-full left-1/2 z-10 mb-1 -translate-x-1/2 rounded-lg bg-ink px-3 py-2 text-xs whitespace-nowrap text-white shadow-lg">
                <p className="text-slate-300">{shortDay(d.day)}</p>
                <p className="font-mono font-semibold">{formatCount(d.views)} views</p>
                {d.agentViews > 0 && <p className="font-mono">{formatCount(d.agentViews)} by AI agents</p>}
                <p className="font-mono">{formatCount(d.uniqueVisitors)} unique people</p>
              </div>
            )}
          </div>
        ))}
      </div>
      <div className="flex justify-between pt-2 text-xs text-slate-500" aria-hidden="true">
        <span>{shortDay(series[0]?.day ?? '')}</span>
        <span>Peak {formatCount(max)} a day</span>
        <span>{shortDay(series[last]?.day ?? '')}</span>
      </div>
      <table className="sr-only">
        <caption>Views, AI agent views and unique visitors by day</caption>
        <thead>
          <tr>
            <th scope="col">Day</th>
            <th scope="col">Views</th>
            <th scope="col">By AI agents</th>
            <th scope="col">Unique visitors</th>
          </tr>
        </thead>
        <tbody>
          {series.map((d) => (
            <tr key={d.day}>
              <td>{shortDay(d.day)}</td>
              <td>{d.views}</td>
              <td>{d.agentViews}</td>
              <td>{d.uniqueVisitors}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  )
}

function Benchmark({ b }: { b: NonNullable<ListingAnalytics['benchmark']> }) {
  const better = (mine: number, median: number) => (mine >= median ? 'text-emerald-700' : 'text-amber-700')
  return (
    <Card title="How you compare">
      <p className="mt-1 text-[15px] text-slate-600">
        Against the median of {b.comparable} other live {b.category} listings priced {b.priceBand}.
      </p>
      <dl className="mt-4 grid gap-4 sm:grid-cols-2">
        <div>
          <dt className="text-sm text-slate-500">Views per day</dt>
          <dd className={`font-mono text-2xl font-semibold ${better(b.viewsPerDay, b.medianViewsPerDay)}`}>{b.viewsPerDay.toFixed(1)}</dd>
          <dd className="text-sm text-slate-500">Median {b.medianViewsPerDay.toFixed(1)}</dd>
        </div>
        <div>
          <dt className="text-sm text-slate-500">Visitors who engage</dt>
          <dd className={`font-mono text-2xl font-semibold ${better(b.engagementRate, b.medianEngagementRate)}`}>{percent(b.engagementRate)}</dd>
          <dd className="text-sm text-slate-500">Median {percent(b.medianEngagementRate)}</dd>
        </div>
      </dl>
      <p className="mt-3 text-sm text-slate-500">Engaged means signing an NDA, sending a message, or making an offer or bid.</p>
    </Card>
  )
}

function AnalyticsBody({ a }: { a: ListingAnalytics }) {
  const f = a.funnel
  const totalViews = f.views
  return (
    <div className="space-y-6">
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Tile
          label="Views"
          value={formatCount(f.views)}
          detail={`${formatCount(f.views - f.agentViews)} by people · ${formatCount(f.agentViews)} by AI agents`}
        />
        <Tile label="Unique visitors" value={formatCount(f.uniqueVisitors)} detail="People, counted per day" />
        <Tile label="Watchers" value={formatCount(f.watchers)} detail={`${formatCount(f.watchersNew)} new in this period`} />
        <Tile label="Offers and bids" value={formatCount(f.offers + f.bids)} detail={`${formatCount(f.buyers)} buyer${f.buyers === 1 ? '' : 's'}`} />
      </div>

      <Card title="Views over time">
        <ViewsChart series={a.series} />
      </Card>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card title="Where visitors come from">
          {a.sources.length === 0 ? (
            <p className="mt-3 text-slate-500">No views yet in this period.</p>
          ) : (
            <ul className="mt-4 space-y-3">
              {a.sources.map((s) => (
                <li key={s.source}>
                  <div className="flex justify-between text-[15px]">
                    <span>{sourceLabel(s.source)}</span>
                    <span className="font-mono">
                      {formatCount(s.views)} <span className="text-slate-500">({percent(s.share)})</span>
                    </span>
                  </div>
                  <div className="mt-1 h-2 rounded-full bg-slate-100" aria-hidden="true">
                    <div className="h-2 rounded-full bg-chart-past" style={{ width: `${Math.max(2, s.share * 100)}%` }} />
                  </div>
                </li>
              ))}
            </ul>
          )}
          {totalViews > 0 && (
            <p className="mt-4 text-sm text-slate-500">
              AI agents are assistants like ChatGPT, Claude and Perplexity reading the listing for someone. Search and training crawlers, you and
              Product Exit staff are never counted.
            </p>
          )}
        </Card>

        <Card title="Funnel">
          <table className="mt-3 w-full text-left text-[15px]">
            <caption className="sr-only">Engagement at each step and the share of unique visitors</caption>
            <thead className="text-sm text-slate-500">
              <tr className="border-b border-slate-200">
                <th scope="col" className="py-2 font-normal">Step</th>
                <th scope="col" className="py-2 text-right font-normal">People</th>
                <th scope="col" className="py-2 text-right font-normal">Of visitors</th>
              </tr>
            </thead>
            <tbody>
              {a.steps.map((s) => (
                <tr key={s.key} className="border-b border-slate-100 last:border-0">
                  <th scope="row" className="py-2 font-normal">{s.label}</th>
                  <td className="py-2 text-right font-mono">{formatCount(s.count)}</td>
                  <td className="py-2 text-right font-mono text-slate-600">{s.key === 'visitors' ? '' : percent(s.rateOfVisitors)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="mt-3 text-sm text-slate-500">
            NDAs: {f.ndaRequests} requested, {f.ndaApproved} approved, {f.ndaDeclined} declined.
          </p>
        </Card>
      </div>

      {f.offers + f.bids > 0 && (
        <Card title="Offers and bids">
          <dl className="mt-3 grid gap-4 sm:grid-cols-3">
            <div>
              <dt className="text-sm text-slate-500">Highest offer</dt>
              <dd className="font-mono text-xl font-semibold">{f.highestOfferCents === null ? '—' : money(f.highestOfferCents, f.currency)}</dd>
            </div>
            <div>
              <dt className="text-sm text-slate-500">Median offer</dt>
              <dd className="font-mono text-xl font-semibold">{f.medianOfferCents === null ? '—' : money(f.medianOfferCents, f.currency)}</dd>
            </div>
            <div>
              <dt className="text-sm text-slate-500">Highest bid</dt>
              <dd className="font-mono text-xl font-semibold">{f.highestBidCents === null ? '—' : money(f.highestBidCents, f.currency)}</dd>
            </div>
          </dl>
        </Card>
      )}

      {a.benchmark && <Benchmark b={a.benchmark} />}

      <Card title="Ways to get more buyers">
        {a.tips.length === 0 ? (
          <p className="mt-3 text-slate-600">Nothing to fix. Your listing covers what buyers look for.</p>
        ) : (
          <ul className="mt-3 divide-y divide-slate-100">
            {a.tips.map((tip) => (
              <li key={tip.key} className="flex flex-wrap items-start justify-between gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-semibold">{tip.title}</p>
                  <p className="text-[15px] text-slate-600">{tip.detail}</p>
                </div>
                <Link to={tip.href} className="press shrink-0 rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold text-brand-700 hover:bg-brand-50">
                  Fix this
                </Link>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  )
}

/** Studio listing → Analytics tab. */
export function ListingAnalyticsPanel({ productId }: { productId: string }) {
  const [range, setRange] = useState<AnalyticsRange>(30)
  const analytics = useListingAnalytics(productId, range)
  return (
    <div>
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <p className="text-[15px] text-slate-600">
          Anonymous counts only. You see who engaged (NDA, message, offer), never who just looked.
        </p>
        <div role="group" aria-label="Time range" className="flex gap-1.5">
          {ranges.map((r) => (
            <button
              key={r}
              type="button"
              aria-pressed={range === r}
              onClick={() => setRange(r)}
              className={`rounded-lg px-3 py-1.5 text-sm font-semibold ${range === r ? 'bg-ink text-white' : 'bg-white text-slate-700 ring-1 ring-slate-200 hover:bg-slate-50'}`}
            >
              {r} days
            </button>
          ))}
        </div>
      </div>
      {analytics.isPending ? (
        <p className="text-slate-500 animate-loading">Loading analytics…</p>
      ) : analytics.isError ? (
        <p role="alert" className="text-red-700">{analytics.error.message}</p>
      ) : analytics.data.listingId === null ? (
        <p className="text-slate-600">Analytics appear once this product has a listing.</p>
      ) : (
        <AnalyticsBody a={analytics.data} />
      )}
    </div>
  )
}
