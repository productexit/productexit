import { DailyBarChart } from '../../components/daily-bar-chart'
import { formatCount, longDate, money } from '../../lib/format'
import type { Boost } from './schemas'

function Figure({ label, value, detail }: { label: string; value: string; detail?: string }) {
  return (
    <div className="rounded-xl border border-slate-200 px-4 py-3">
      <dt className="text-sm text-slate-500">{label}</dt>
      <dd className="mt-0.5 font-mono text-xl font-semibold">{value}</dd>
      {detail && <dd className="text-xs text-slate-500">{detail}</dd>}
    </div>
  )
}

/** Delivery so far: reach against the promise, impressions, clicks, spend against the media budget, the days, and a daily chart. */
export function BoostResults({ boost }: { boost: Boost }) {
  const currency = boost.currency.toUpperCase()
  const reachMet = boost.reach >= boost.minReach
  return (
    <div className="mt-4">
      <dl className="grid grid-cols-2 gap-3">
        <Figure
          label="People reached"
          value={formatCount(boost.reach)}
          detail={`${reachMet ? 'Met' : 'Aiming for'} at least ${formatCount(boost.minReach)}`}
        />
        <Figure label="Impressions" value={formatCount(boost.impressions)} />
        <Figure label="Clicks" value={formatCount(boost.clicks)} />
        <Figure
          label="Ad spend"
          value={money(boost.spendCents, currency)}
          detail={`of ${money(boost.mediaBudgetCents, currency)} media budget`}
        />
        {boost.daysLeft !== null && (
          <Figure label="Days left" value={formatCount(boost.daysLeft)} detail={boost.endsAt ? `Ends ${longDate(boost.endsAt)}` : undefined} />
        )}
      </dl>
      {boost.lastSyncedAt && <p className="mt-2 text-xs text-slate-500">Figures from the ad platform, updated {longDate(boost.lastSyncedAt)}.</p>}
      {boost.daily.length > 0 && <DailyClicks boost={boost} />}
      {boost.during && <During boost={boost} />}
    </div>
  )
}

function DailyClicks({ boost }: { boost: Boost }) {
  const days = boost.daily
  const currency = boost.currency.toUpperCase()
  return (
    <div className="mt-5">
      <h4 className="text-sm font-semibold text-slate-700">Clicks by day</h4>
      <DailyBarChart
        bars={days.map((d) => ({ day: d.day, value: d.clicks }))}
        tooltip={(i) => {
          const d = days[i]!
          return (
            <>
              <p className="font-mono font-semibold">{formatCount(d.clicks)} clicks</p>
              <p className="font-mono">{formatCount(d.impressions)} impressions</p>
              <p className="font-mono">{money(d.spendCents, currency)} spent</p>
            </>
          )
        }}
        peak={(max) => `Peak ${formatCount(max)} clicks a day`}
        caption="Clicks, impressions, reach and spend by day"
        columns={['Clicks', 'Impressions', 'Reach', 'Spend']}
        cells={(i) => [days[i]!.clicks, days[i]!.impressions, days[i]!.reach, money(days[i]!.spendCents, currency)]}
      />
    </div>
  )
}

/** What happened on the listing while the boost ran: counts only, never "caused by". */
function During({ boost }: { boost: Boost }) {
  const d = boost.during!
  const rows: [string, number][] = [
    ['Listing views from the ad', d.paidViews],
    ['NDA requests', d.ndaRequests],
    ['Messages', d.messages],
    ['New watchers', d.watches],
    ['Offers', d.offers],
  ]
  return (
    <div className="mt-5">
      <h4 className="text-sm font-semibold text-slate-700">During your boost</h4>
      <p className="text-xs text-slate-500">
        What happened on your listing while the boost ran. Not all of it came from the ad.
      </p>
      <dl className="mt-2 divide-y divide-slate-100 text-[15px]">
        {rows.map(([label, n]) => (
          <div key={label} className="flex justify-between py-1.5">
            <dt className="text-slate-600">{label}</dt>
            <dd className="font-mono font-semibold">{formatCount(n)}</dd>
          </div>
        ))}
      </dl>
    </div>
  )
}
