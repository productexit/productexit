import { FormError } from '../../components/form'
import { Stat } from '../../components/stat'
import { useNewsletterOverview } from '../../features/newsletter/api'
import { WeeklyEmailsPanel } from '../../features/newsletter/weekly-emails'
import { utcDate } from '../../lib/format'

/** The page each signup source stands for. A source without a name here shows as it is stored. */
const sourceNames: Record<string, string> = {
  newsletter_page: 'Weekly digest page',
  homepage: 'Homepage',
  marketplace: 'Marketplace',
  listing: 'Listing pages',
  guide: 'Guides',
  sold: 'Recently sold',
  valuation: 'Valuation report',
  empty_marketplace: 'Empty marketplace',
  empty_category: 'Empty category',
}

/** Admin: when the digest and the seller reports go out, who gets the digest, and which pages they signed up on. */
export function AdminNewsletterPage() {
  const overview = useNewsletterOverview()
  const data = overview.data

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Weekly emails</h2>
      <p className="mt-1 text-slate-600">
        The digest for buyers and the listing reports for sellers. Choose when they go out by themselves, or queue one for another time.
      </p>
      <WeeklyEmailsPanel />
      <h3 className="mt-10 text-xl font-semibold">Digest readers</h3>
      {overview.isPending && <p className="mt-6 text-slate-500" aria-busy="true">Loading…</p>}
      {overview.isLoadingError && <div className="mt-6"><FormError error={overview.error} /></div>}
      {data && (
        <>
          <dl className="mt-3 grid gap-4 sm:grid-cols-2">
            <Stat label="Would get the next issue" value={data.nextIssueRecipients} />
            <Stat
              label={data.lastIssue ? `Got the issue of ${utcDate(data.lastIssue.week)}` : 'Last issue'}
              value={data.lastIssue ? data.lastIssue.recipients : 'None yet'}
            />
          </dl>
          <h3 className="mt-8 text-xl font-semibold">Visitor signups by page</h3>
          {data.sources.length === 0 ? (
            <p className="mt-3 text-slate-600">No visitor has signed up yet.</p>
          ) : (
            <div className="mt-3 overflow-x-auto rounded-xl border border-slate-200 bg-white">
              <table className="w-full text-left text-[15px]">
                <thead className="bg-slate-50 text-sm text-slate-600">
                  <tr>
                    <th scope="col" className="px-4 py-3">Page</th>
                    <th scope="col" className="px-4 py-3">Subscribed</th>
                    <th scope="col" className="px-4 py-3">Not confirmed</th>
                    <th scope="col" className="px-4 py-3">Unsubscribed</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {data.sources.map((s) => (
                    <tr key={s.source}>
                      <th scope="row" className="px-4 py-3 font-medium">{sourceNames[s.source] ?? (s.source || 'Unknown')}</th>
                      <td className="px-4 py-3 font-mono">{s.active}</td>
                      <td className="px-4 py-3 font-mono">{s.waiting}</td>
                      <td className="px-4 py-3 font-mono">{s.unsubscribed}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <p className="mt-3 text-sm text-slate-500">Signups that are never confirmed are deleted after 30 days.</p>
        </>
      )}
    </div>
  )
}
