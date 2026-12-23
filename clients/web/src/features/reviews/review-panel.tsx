import { useId, useState } from 'react'
import { FormError } from '../../components/form'
import { longDate } from '../../lib/format'
import { useDealReview, useSubmitReview } from './api'
import { ReviewCard } from './review-card'
import type { DealReviewState } from './schemas'

const MAX_BODY = 2000

/** The deal room's review panel, shown once the deal is complete. */
export function ReviewPanel({ dealId }: { dealId: string }) {
  const state = useDealReview(dealId, true)
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7" aria-labelledby="review-heading">
      <h2 id="review-heading" className="text-xl font-bold">Reviews</h2>
      {state.isPending ? (
        <p className="mt-3 text-slate-500 animate-loading">Loading…</p>
      ) : state.isLoadingError ? (
        <p role="alert" className="mt-3 text-red-700">{state.error.message}</p>
      ) : (
        <Body dealId={dealId} state={state.data} />
      )}
    </section>
  )
}

function Body({ dealId, state }: { dealId: string; state: DealReviewState }) {
  return (
    <div className="mt-3 space-y-4">
      {state.canReview && <ReviewForm dealId={dealId} state={state} />}
      {!state.canReview && !state.mine && <p className="text-slate-600">The review period for this deal has ended.</p>}
      {state.mine && state.mine.publishedAt === null && (
        <p role="status" className="rounded-lg bg-slate-50 p-3 text-slate-700">
          You reviewed {state.revieweeName}. Reviews stay hidden until both of you have written one
          {state.publishesAt ? `, or until ${longDate(state.publishesAt)}` : ''}.
        </p>
      )}
      {state.theirs && (
        <div>
          <h3 className="mb-2 font-semibold">{state.revieweeName} reviewed you</h3>
          <ReviewCard review={state.theirs} mine />
        </div>
      )}
      {state.mine && state.mine.publishedAt !== null && (
        <div>
          <h3 className="mb-2 font-semibold">Your review of {state.revieweeName}</h3>
          <ReviewCard review={state.mine} />
        </div>
      )}
    </div>
  )
}

function ScoreField({ label, value, onChange }: { label: string; value: number; onChange: (n: number) => void }) {
  const id = useId()
  return (
    <fieldset>
      <legend id={id} className="text-sm font-medium text-slate-700">{label}</legend>
      <div className="mt-1 flex gap-1" role="radiogroup" aria-labelledby={id}>
        {[1, 2, 3, 4, 5].map((n) => (
          <label key={n} className={`flex size-10 cursor-pointer items-center justify-center rounded-lg border font-semibold has-focus-visible:ring-2 has-focus-visible:ring-brand-600 ${value === n ? 'border-ink bg-ink text-white' : 'border-slate-300 hover:bg-slate-50'}`}>
            <input type="radio" name={id} value={n} checked={value === n} onChange={() => onChange(n)} className="sr-only" aria-label={`${label}: ${n} of 5`} />
            {n}
          </label>
        ))}
      </div>
    </fieldset>
  )
}

function ReviewForm({ dealId, state }: { dealId: string; state: DealReviewState }) {
  const submit = useSubmitReview(dealId)
  const aboutSeller = state.revieweeRole === 'seller'
  const [rating, setRating] = useState(0)
  const [accuracy, setAccuracy] = useState(0)
  const [communication, setCommunication] = useState(0)
  const [handover, setHandover] = useState(0)
  const [body, setBody] = useState('')
  const complete = rating > 0 && communication > 0 && (!aboutSeller || (accuracy > 0 && handover > 0))

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        submit.mutate({
          rating,
          communication,
          accuracy: aboutSeller ? accuracy : null,
          handover: aboutSeller ? handover : null,
          body: body.trim(),
        })
      }}
    >
      <p className="text-slate-700">
        How was it dealing with {state.revieweeName}? Your review stays hidden until they have reviewed you too, or 14 days pass, so neither of you can react to the other.
        {state.windowEndsAt && ` You can review until ${longDate(state.windowEndsAt)}.`} Reviews can't be edited once sent.
      </p>
      <ScoreField label="Overall" value={rating} onChange={setRating} />
      {aboutSeller && <ScoreField label="Was the listing accurate?" value={accuracy} onChange={setAccuracy} />}
      <ScoreField label="Communication" value={communication} onChange={setCommunication} />
      {aboutSeller && <ScoreField label="Handover" value={handover} onChange={setHandover} />}
      <label className="block text-sm font-medium text-slate-700">
        Your review (optional)
        <textarea value={body} onChange={(e) => setBody(e.target.value)} rows={4} maxLength={MAX_BODY} className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
      </label>
      <FormError error={submit.error} />
      <button type="submit" disabled={submit.isPending || !complete} className="press rounded-xl bg-ink px-5 py-3 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
        Send review
      </button>
    </form>
  )
}
