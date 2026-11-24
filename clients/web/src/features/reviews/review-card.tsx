import { useState } from 'react'
import { Link } from 'react-router'
import { FormError } from '../../components/form'
import { initials, longDate } from '../../lib/format'
import { useReplyToReview, useReportReview } from './api'
import { Stars } from './rating'
import type { Review } from './schemas'

const MAX_REPLY = 1000
const MAX_REPORT = 1000

/** One published review. The reviewee (`mine`) can reply once and report it. */
export function ReviewCard({ review, mine = false }: { review: Review; mine?: boolean }) {
  const [replying, setReplying] = useState(false)
  const [reporting, setReporting] = useState(false)
  const published = review.publishedAt !== null
  return (
    <article className="rounded-xl border border-slate-200 bg-white p-5" aria-label={`Review by ${review.reviewerName}`}>
      <div className="flex flex-wrap items-center gap-3">
        {review.reviewerAvatarUrl ? (
          <img src={review.reviewerAvatarUrl} alt="" className="size-9 rounded-full object-cover" />
        ) : (
          <span className="flex size-9 items-center justify-center rounded-full bg-orange-50 text-sm font-semibold text-orange-700" aria-hidden="true">
            {initials(review.reviewerName)}
          </span>
        )}
        <div>
          <p className="font-semibold">
            <Link to={`/u/${review.reviewerId}`} className="hover:text-brand-700">{review.reviewerName}</Link>
            <span className="font-normal text-slate-500"> · {review.reviewerRole === 'buyer' ? 'Buyer' : 'Seller'} of {review.listingName}</span>
          </p>
          <p className="text-sm text-slate-500">{longDate(review.publishedAt ?? review.createdAt)}</p>
        </div>
        <Stars value={review.rating} className="ml-auto text-lg" />
      </div>
      <dl className="mt-3 flex flex-wrap gap-x-5 gap-y-1 text-sm text-slate-600">
        {review.accuracy !== null && <div className="flex gap-1.5"><dt>Listing accuracy</dt><dd className="font-mono">{review.accuracy}/5</dd></div>}
        <div className="flex gap-1.5"><dt>Communication</dt><dd className="font-mono">{review.communication}/5</dd></div>
        {review.handover !== null && <div className="flex gap-1.5"><dt>Handover</dt><dd className="font-mono">{review.handover}/5</dd></div>}
      </dl>
      {review.body && <p className="mt-3 whitespace-pre-wrap text-slate-800">{review.body}</p>}
      {review.reply && (
        <div className="mt-4 rounded-lg bg-slate-50 p-3">
          <p className="text-sm font-semibold">Reply · {longDate(review.reply.createdAt)}</p>
          <p className="mt-1 whitespace-pre-wrap text-slate-700">{review.reply.body}</p>
        </div>
      )}
      {mine && published && (
        <div className="mt-3 flex flex-wrap gap-4 text-sm">
          {!review.reply && !replying && (
            <button type="button" onClick={() => setReplying(true)} className="font-semibold text-brand-700 hover:underline">Reply publicly</button>
          )}
          {!reporting && (
            <button type="button" onClick={() => setReporting(true)} className="font-semibold text-slate-600 hover:underline">Report this review</button>
          )}
        </div>
      )}
      {replying && <ReplyForm review={review} onDone={() => setReplying(false)} />}
      {reporting && <ReportForm review={review} onDone={() => setReporting(false)} />}
    </article>
  )
}

function ReplyForm({ review, onDone }: { review: Review; onDone: () => void }) {
  const reply = useReplyToReview(review.dealId)
  const [body, setBody] = useState('')
  return (
    <form
      className="mt-3 space-y-2"
      onSubmit={(e) => {
        e.preventDefault()
        reply.mutate({ reviewId: review.id, body: body.trim() }, { onSuccess: onDone })
      }}
    >
      <label className="block text-sm font-medium text-slate-700">
        Your public reply (one only, it can't be edited)
        <textarea value={body} onChange={(e) => setBody(e.target.value)} rows={3} maxLength={MAX_REPLY} required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
      </label>
      <FormError error={reply.error} />
      <div className="flex gap-2">
        <button type="submit" disabled={reply.isPending || body.trim() === ''} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white disabled:opacity-60">Post reply</button>
        <button type="button" onClick={onDone} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
      </div>
    </form>
  )
}

function ReportForm({ review, onDone }: { review: Review; onDone: () => void }) {
  const report = useReportReview()
  const [reason, setReason] = useState('')
  if (report.isSuccess) return <p role="status" className="mt-3 text-sm text-emerald-800">Thanks. Our team will look at this review.</p>
  return (
    <form
      className="mt-3 space-y-2"
      onSubmit={(e) => {
        e.preventDefault()
        report.mutate({ reviewId: review.id, reason: reason.trim() })
      }}
    >
      <label className="block text-sm font-medium text-slate-700">
        What is wrong with this review?
        <textarea value={reason} onChange={(e) => setReason(e.target.value)} rows={3} maxLength={MAX_REPORT} required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
      </label>
      <FormError error={report.error} />
      <div className="flex gap-2">
        <button type="submit" disabled={report.isPending || reason.trim() === ''} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white disabled:opacity-60">Send report</button>
        <button type="button" onClick={onDone} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
      </div>
    </form>
  )
}
