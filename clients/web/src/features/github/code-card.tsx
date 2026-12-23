import { formatCount, longDate, percentFromBps } from '../../lib/format'
import type { ListingCode } from './schemas'

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-sm text-slate-500">{label}</dt>
      <dd className="mt-0.5 font-mono text-lg">{value}</dd>
    </div>
  )
}

function age(months: number): string {
  if (months < 1) return 'Under a month'
  if (months < 24) return `${months} ${months === 1 ? 'month' : 'months'}`
  return `${(months / 12).toFixed(1).replace(/\.0$/, '')} years`
}

/** Code stats read from GitHub. Repository names show only when the seller chose to. */
export function CodeCard({ code }: { code: ListingCode }) {
  const languages = code.languages.slice(0, 4)
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7" aria-labelledby="code-heading">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h2 id="code-heading" className="text-2xl font-bold tracking-tight">Code</h2>
        {code.verified && (
          <span className="rounded-full bg-brand-50 px-3 py-1 text-sm font-semibold text-brand-700">Verified via GitHub</span>
        )}
      </div>
      <dl className="mt-5 grid grid-cols-2 gap-5 sm:grid-cols-3">
        <Fact label="Commits, last 30 days" value={formatCount(code.commits30d)} />
        <Fact label="Commits, last 90 days" value={formatCount(code.commits90d)} />
        <Fact label="Last commit" value={code.lastCommitAt ? longDate(code.lastCommitAt) : '—'} />
        <Fact label="Contributors" value={code.contributors > 0 ? formatCount(code.contributors) : '—'} />
        <Fact label="Repository age" value={age(code.repoAgeMonths)} />
        <Fact label="Open issues" value={formatCount(code.openIssues)} />
        <Fact label="Lines of code (approx.)" value={`~${formatCount(code.approxLines)}`} />
        <Fact label="CI configured" value={code.ciConfigured ? 'Yes' : 'No'} />
      </dl>
      {languages.length > 0 && (
        <p className="mt-5 text-[15px] text-slate-600">
          {languages.map((l) => `${l.name} ${percentFromBps(l.shareBps, 1)}`).join(' · ')}
        </p>
      )}
      {code.repoNames.length > 0 && (
        <p className="mt-3 font-mono text-sm text-slate-600">{code.repoNames.join(', ')}</p>
      )}
      <p className="mt-4 text-sm text-slate-500">
        Read-only statistics. The source code itself is never shared through Product Exit.
      </p>
    </section>
  )
}
