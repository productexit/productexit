import { Link, useParams } from 'react-router'
import { useCaseStudy } from '../features/sold/api'
import { saleMultiple, salePrice, saleTitle } from '../features/sold/format'
import { shortDate } from '../lib/format'
import { PageError } from '../components/page-error'

/** /sold/stories/<id>: a published success story, with the timeline from the deal. */
export function CaseStudyPage() {
  const { storyId = '' } = useParams()
  const story = useCaseStudy(storyId)
  if (story.isLoadingError) return <PageError error={story.error} onRetry={() => void story.refetch()} />
  if (story.isPending) return <p className="mx-auto max-w-3xl px-6 py-16 text-slate-500" aria-busy="true">Loading…</p>
  const cs = story.data
  const paragraphs = cs.summary.split(/\n\s*\n/).map((p) => p.trim()).filter(Boolean)

  return (
    <article className="mx-auto max-w-3xl px-6 py-12">
      <nav aria-label="Breadcrumb">
        <ol className="flex gap-2 text-[15px] text-slate-600">
          <li><Link to="/sold" className="hover:text-ink">Recently sold</Link> /</li>
          <li aria-current="page" className="text-ink">Success story</li>
        </ol>
      </nav>
      <h1 className="font-display mt-6 text-5xl">{cs.headline}</h1>
      <p className="mt-4 text-slate-600">
        {saleTitle(cs.sale)} sold for {salePrice(cs.sale)}
        {saleMultiple(cs.multipleX100) && <> · {saleMultiple(cs.multipleX100)}</>}
        {cs.sale.daysToSell !== null && <> · {cs.sale.daysToSell} days to sell</>}.
      </p>

      <div className="mt-8 space-y-4 text-[17px] leading-relaxed text-slate-700">
        {paragraphs.map((p, i) => <p key={i}>{p}</p>)}
      </div>

      {cs.quotes.length > 0 && (
        <div className="mt-10 space-y-6">
          {cs.quotes.map((q, i) => (
            <blockquote key={i} className="border-l-4 border-brand-600 pl-5">
              <p className="text-xl leading-relaxed text-ink">“{q.text}”</p>
              <footer className="mt-2 text-slate-600">{q.author}{q.role && `, ${q.role}`}</footer>
            </blockquote>
          ))}
        </div>
      )}

      {cs.timeline.length > 0 && (
        <section aria-labelledby="timeline-heading" className="mt-12">
          <h2 id="timeline-heading" className="font-display text-2xl">How the deal went</h2>
          <ol className="mt-4 space-y-3 border-l border-slate-200 pl-6">
            {cs.timeline.map((e, i) => (
              <li key={i} className="relative">
                <span className="absolute -left-[1.85rem] top-2 h-2.5 w-2.5 rounded-full bg-brand-600" aria-hidden="true" />
                <p className="font-semibold text-ink">{e.label}</p>
                <p className="text-sm text-slate-500">{shortDate(e.at)}</p>
              </li>
            ))}
          </ol>
        </section>
      )}
    </article>
  )
}
