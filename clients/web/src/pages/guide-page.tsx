import { Link, useParams } from 'react-router'
import { DigestPanel } from '../features/newsletter/digest-form'
import { useGuide } from '../features/sold/api'
import { GuideMarkdown } from '../features/sold/guide-markdown'
import { shortDate } from '../lib/format'
import { PageError } from '../components/page-error'

/** /guides/<slug>: one guide. */
export function GuidePage() {
  const { slug = '' } = useParams()
  const guide = useGuide(slug)
  if (guide.isLoadingError) return <PageError error={guide.error} onRetry={() => void guide.refetch()} />
  if (guide.isPending) return <p className="mx-auto max-w-3xl px-6 py-16 text-slate-500" aria-busy="true">Loading…</p>
  const g = guide.data
  return (
    <article className="mx-auto max-w-3xl px-6 py-12">
      <nav aria-label="Breadcrumb">
        <ol className="flex gap-2 text-[15px] text-slate-600">
          <li><Link to="/guides" className="hover:text-ink">Guides</Link> /</li>
          <li aria-current="page" className="text-ink">{g.title}</li>
        </ol>
      </nav>
      <h1 className="font-display mt-6 text-5xl">{g.title}</h1>
      <p className="mt-3 text-sm text-slate-500">By {g.author} · {shortDate(g.date)}</p>
      <p className="mt-6 text-xl leading-relaxed text-slate-600">{g.description}</p>
      <div className="mt-8">
        <GuideMarkdown source={g.body} />
      </div>
      {/* Not under a help article: its reader has a problem to solve. */}
      {!g.tags.includes('help') && (
        <DigestPanel source="guide" title="Get the next one by email" className="mt-14">
          One guide and the week’s new listings, every Monday.
        </DigestPanel>
      )}
    </article>
  )
}
