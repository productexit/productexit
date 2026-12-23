import { useState, type FormEvent } from 'react'
import { ApiError } from '../lib/api'
import { shortDate } from '../lib/format'
import { useAdminCaseStudies, useCreateCaseStudy, usePublishCaseStudy, type CaseStudyDraft } from '../features/sold/api'
import type { CaseStudy } from '../features/sold/schemas'

const emptyQuote = { text: '', author: '', role: '' }

/** Staff: draft success stories from completed deals both parties agreed to, then publish them. */
export function AdminCaseStudiesPage() {
  const stories = useAdminCaseStudies()
  return (
    <div className="space-y-10">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">Success stories</h2>
        <p className="mt-2 max-w-3xl text-slate-600">
          A story needs both parties' consent on the deal. Its timeline and multiple are copied from the deal when it is drafted.
          Publish it to show it on Recently sold. Withdrawn consent takes it down at once.
        </p>
      </header>
      <NewStoryForm />
      <section aria-labelledby="stories-list-heading">
        <h3 id="stories-list-heading" className="text-xl font-bold">All stories</h3>
        {stories.isPending ? (
          <p className="mt-4 text-slate-500" aria-busy="true">Loading…</p>
        ) : stories.isLoadingError ? (
          <p role="alert" className="mt-4 text-red-700">{stories.error.message}</p>
        ) : stories.data.length === 0 ? (
          <p className="mt-4 text-slate-600">No stories yet.</p>
        ) : (
          <ul className="mt-4 divide-y divide-slate-200 rounded-2xl border border-slate-200 bg-white">
            {stories.data.map((s) => <StoryRow key={s.id} story={s} />)}
          </ul>
        )}
      </section>
    </div>
  )
}

function StoryRow({ story }: { story: CaseStudy }) {
  const publish = usePublishCaseStudy()
  const consented = story.sellerConsent && story.buyerConsent
  const status = !story.publishedAt ? 'Draft' : consented ? 'Published' : 'Consent withdrawn'
  const error = publish.error instanceof ApiError ? publish.error.message : publish.error ? 'The change could not be saved.' : null
  return (
    <li className="flex flex-wrap items-start justify-between gap-4 p-5">
      <div className="min-w-0">
        <p className="font-semibold text-ink">{story.headline}</p>
        <p className="mt-1 text-sm text-slate-600">
          Deal {story.dealRef} · {status} · {story.sale.visibility === 'full' ? 'Full sale' : 'Anonymous sale'}
          {story.publishedAt && ` · published ${shortDate(story.publishedAt)}`}
        </p>
        <p className="mt-1 text-sm text-slate-500">
          Seller {story.sellerConsent ? 'agreed' : 'has not agreed'} · buyer {story.buyerConsent ? 'agreed' : 'has not agreed'}
        </p>
        {error && <p role="alert" className="mt-2 text-sm text-red-700">{error}</p>}
      </div>
      <button
        type="button"
        disabled={publish.isPending || (!story.publishedAt && !consented)}
        onClick={() => publish.mutate({ id: story.id, published: !story.publishedAt })}
        className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50 disabled:opacity-60"
      >
        {story.publishedAt ? 'Unpublish' : 'Publish'}
      </button>
    </li>
  )
}

function NewStoryForm() {
  const create = useCreateCaseStudy()
  const [dealId, setDealId] = useState('')
  const [headline, setHeadline] = useState('')
  const [summary, setSummary] = useState('')
  const [quotes, setQuotes] = useState([emptyQuote])
  const error = create.error instanceof ApiError ? create.error.message : create.error ? 'The story could not be drafted.' : null

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const draft: CaseStudyDraft = {
      dealId: dealId.trim(),
      headline: headline.trim(),
      summary: summary.trim(),
      quotes: quotes.filter((q) => q.text.trim() !== ''),
    }
    create.mutate(draft, {
      onSuccess: () => {
        setDealId(''); setHeadline(''); setSummary(''); setQuotes([emptyQuote])
      },
    })
  }

  const inputClass = 'mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-ink'
  return (
    <form onSubmit={submit} className="rounded-2xl border border-slate-200 bg-white p-6">
      <h3 className="text-xl font-bold">Draft a story</h3>
      <p className="mt-1 text-sm text-slate-600">Paste the deal's id from its deal room address (/deals/&lt;id&gt;).</p>
      <div className="mt-5 grid gap-5 md:grid-cols-2">
        <label className="block text-sm font-semibold text-ink">
          Deal id
          <input required value={dealId} onChange={(e) => setDealId(e.target.value)} className={inputClass} />
        </label>
        <label className="block text-sm font-semibold text-ink">
          Headline
          <input required maxLength={120} value={headline} onChange={(e) => setHeadline(e.target.value)} className={inputClass} />
        </label>
      </div>
      <label className="mt-5 block text-sm font-semibold text-ink">
        Summary (plain text, blank lines start a new paragraph)
        <textarea rows={5} maxLength={4000} value={summary} onChange={(e) => setSummary(e.target.value)} className={inputClass} />
      </label>
      <fieldset className="mt-5 space-y-4">
        <legend className="text-sm font-semibold text-ink">Quotes (up to three)</legend>
        {quotes.map((q, i) => (
          <div key={i} className="grid gap-3 md:grid-cols-[2fr_1fr_1fr]">
            <input
              aria-label={`Quote ${i + 1} text`}
              placeholder="Quote"
              maxLength={500}
              value={q.text}
              onChange={(e) => setQuotes(quotes.map((x, j) => (j === i ? { ...x, text: e.target.value } : x)))}
              className={inputClass}
            />
            <input
              aria-label={`Quote ${i + 1} author`}
              placeholder="Author"
              maxLength={80}
              value={q.author}
              onChange={(e) => setQuotes(quotes.map((x, j) => (j === i ? { ...x, author: e.target.value } : x)))}
              className={inputClass}
            />
            <input
              aria-label={`Quote ${i + 1} role`}
              placeholder="Role"
              maxLength={80}
              value={q.role}
              onChange={(e) => setQuotes(quotes.map((x, j) => (j === i ? { ...x, role: e.target.value } : x)))}
              className={inputClass}
            />
          </div>
        ))}
        {quotes.length < 3 && (
          <button type="button" onClick={() => setQuotes([...quotes, emptyQuote])} className="text-sm font-semibold text-brand-700">
            Add a quote
          </button>
        )}
      </fieldset>
      {error && <p role="alert" className="mt-4 text-sm text-red-700">{error}</p>}
      <button type="submit" disabled={create.isPending} className="mt-6 rounded-lg bg-ink px-5 py-2.5 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
        {create.isPending ? 'Drafting…' : 'Draft story'}
      </button>
    </form>
  )
}
