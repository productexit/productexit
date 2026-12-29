import { Link } from 'react-router'
import { DigestPanel } from '../features/newsletter/digest-form'
import { useGuides } from '../features/sold/api'
import { shortDate } from '../lib/format'

/** /guides: practical articles for people selling or buying a software business. */
export function GuidesPage() {
  const guides = useGuides()
  return (
    <div className="mx-auto max-w-5xl px-6 py-12 lg:px-10">
      <nav aria-label="Breadcrumb">
        <ol className="flex gap-2 text-[15px] text-slate-600">
          <li><Link to="/listings" className="hover:text-ink">Marketplace</Link> /</li>
          <li aria-current="page" className="text-ink">Guides</li>
        </ol>
      </nav>
      <h1 className="font-display mt-6 text-5xl">Guides to buying and selling software and SaaS</h1>
      <p className="mt-4 max-w-3xl text-lg leading-relaxed text-slate-600">
        Valuation, due diligence, deal structure, escrow and handover, written for first-time sellers and buyers.
      </p>
      {guides.isPending ? (
        <p className="mt-10 text-slate-500" aria-busy="true">Loading…</p>
      ) : guides.isLoadingError ? (
        <p role="alert" className="mt-10 text-red-700">{guides.error.message}</p>
      ) : (
        <ul className="mt-10 grid gap-5 md:grid-cols-2">
          {guides.data.map((g) => (
            <li key={g.slug}>
              <Link to={`/guides/${g.slug}`} className="block h-full rounded-2xl border border-slate-200 bg-white p-6 hover:border-brand-600">
                <p className="text-sm text-slate-500">{shortDate(g.date)} · {g.tags.join(', ')}</p>
                <h2 className="font-display mt-2 text-2xl text-ink">{g.title}</h2>
                <p className="mt-2 text-slate-600">{g.description}</p>
              </Link>
            </li>
          ))}
        </ul>
      )}
      <DigestPanel source="guide" title="Get a guide by email" className="mt-14">
        One guide and the week’s new listings, every Monday.
      </DigestPanel>
    </div>
  )
}
