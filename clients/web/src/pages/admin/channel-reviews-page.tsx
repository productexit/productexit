import { useId, useRef, useState } from 'react'
import { Link } from 'react-router'
import {
  downloadChannelReviewFile,
  useAdminChannelReviews,
  useDecideChannelReview,
  type AdminChannelReview,
  type ChannelReviewDecision,
  type ChannelReviewQueue,
} from '../../features/admin/channel-reviews-api'
import { ExternalLink } from '../../features/links/external-link'
import { fileSize, money, shortDate, utcDate } from '../../lib/format'

const filters: { value: ChannelReviewQueue; label: string }[] = [
  { value: 'pending', label: 'Pending' },
  { value: 'approved', label: 'Approved' },
  { value: 'declined', label: 'Declined' },
]

function Decision({ review, onDecided }: { review: AdminChannelReview; onDecided: (message: string) => void }) {
  const decide = useDecideChannelReview(review.id)
  const [reason, setReason] = useState('')
  const reasonId = useId()

  function send(body: ChannelReviewDecision) {
    if (decide.isPending) return
    decide.mutate(body, { onSuccess: () => onDecided(`${review.productName}: ${body.decision === 'approve' ? 'approved' : 'declined'}. The seller has been told.`) })
  }

  return (
    <div className="mt-4 space-y-3 border-t border-slate-100 pt-4">
      <button
        type="button"
        aria-disabled={decide.isPending}
        aria-label={`Approve ${review.productName}`}
        onClick={() => send({ decision: 'approve' })}
        className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-700 aria-disabled:opacity-60"
      >
        Approve
      </button>
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          if (reason.trim() !== '') send({ decision: 'decline', reason: reason.trim() })
        }}
      >
        <div className="min-w-64 flex-1">
          <label htmlFor={reasonId} className="text-sm">Reason for declining (the seller sees it)</label>
          <textarea id={reasonId} rows={2} value={reason} maxLength={1000} onChange={(e) => setReason(e.target.value)}
            className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2" />
        </div>
        <button
          type="submit"
          disabled={reason.trim() === ''}
          aria-disabled={decide.isPending}
          aria-label={`Decline ${review.productName}`}
          className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60 aria-disabled:opacity-60"
        >
          Decline
        </button>
      </form>
      {decide.isError && <p role="alert" className="text-sm text-red-700">{decide.error.message}</p>}
    </div>
  )
}

function ReviewRow({ review, onDecided }: { review: AdminChannelReview; onDecided: (message: string) => void }) {
  const [downloadError, setDownloadError] = useState('')
  return (
    <li className="py-5">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h3 className="text-lg font-semibold">{review.productName}</h3>
        <p className="text-sm text-slate-500">Sent {shortDate(review.submittedAt)}</p>
      </div>
      <p className="mt-1 text-sm text-slate-600">
        <Link to={`/admin/users/${review.sellerId}`} className="font-semibold text-brand-700 hover:underline">{review.sellerName}</Link>
        {' · '}{review.sellerEmail}
      </p>
      {review.otherProducts > 0 && (
        <p className="mt-3 rounded-lg bg-orange-50 p-3 text-sm font-medium text-orange-900">
          {review.otherProducts === 1 ? '1 other product claims' : `${review.otherProducts} other products claim`} this same channel. Check who really owns it before you approve.
        </p>
      )}
      <dl className="mt-3 grid gap-3 text-sm sm:grid-cols-3">
        <div className="min-w-0">
          <dt className="text-slate-500">Channel</dt>
          <dd><ExternalLink url={review.channelUrl} className="font-semibold break-all text-brand-700 hover:underline">{review.channelUrl}</ExternalLink></dd>
        </div>
        <div>
          <dt className="text-slate-500">Monthly revenue claimed</dt>
          <dd className="font-mono text-base">{money(review.monthlyRevenueCents, review.currency)}</dd>
        </div>
        <div>
          <dt className="text-slate-500">Period</dt>
          <dd>{utcDate(review.periodFrom)} to {utcDate(review.periodTo)}</dd>
        </div>
      </dl>
      <ul aria-label={`Exports for ${review.productName}`} className="mt-3 space-y-1 text-sm">
        {review.files.map((file) => (
          <li key={file.id}>
            <button
              type="button"
              onClick={() => {
                setDownloadError('')
                downloadChannelReviewFile(review.id, file).catch(() => setDownloadError(`Couldn’t download ${file.fileName}.`))
              }}
              className="font-semibold break-all text-brand-700 hover:underline"
            >
              Download {file.fileName}
            </button>{' '}
            <span className="text-slate-500">({fileSize(file.sizeBytes)})</span>
          </li>
        ))}
      </ul>
      {downloadError && <p role="alert" className="mt-2 text-sm text-red-700">{downloadError}</p>}
      {review.decidedAt && (
        <p className="mt-3 text-sm text-slate-600">
          {review.status === 'declined' ? 'Declined' : 'Approved'} {shortDate(review.decidedAt)}{review.reason ? `: ${review.reason}` : ''}
        </p>
      )}
      {review.status === 'pending' && <Decision review={review} onDecided={onDecided} />}
    </li>
  )
}

/** Admin review of the revenue exports sellers of YouTube channels upload. */
export function AdminChannelReviewsPage() {
  const [status, setStatus] = useState<ChannelReviewQueue>('pending')
  const reviews = useAdminChannelReviews(status)
  const [notice, setNotice] = useState('')
  const headingRef = useRef<HTMLHeadingElement>(null)

  return (
    <div>
      <h2 ref={headingRef} tabIndex={-1} className="text-3xl font-bold tracking-tight focus:outline-none">Channel revenue reviews</h2>
      <p className="mt-1 max-w-3xl text-slate-600">
        Check that the exports show the monthly revenue the seller claims, for this channel and this period. Buyers see the date you approved
        it, never the files, and it isn’t shown as verified revenue. Every download and decision is written to the audit log.
      </p>
      <div className="mt-4 flex flex-wrap gap-2" role="group" aria-label="Review status">
        {filters.map((filter) => (
          <button
            key={filter.value}
            type="button"
            aria-pressed={status === filter.value}
            onClick={() => {
              setStatus(filter.value)
              setNotice('')
            }}
            className={`rounded-full px-3 py-1 text-sm font-semibold ${status === filter.value ? 'bg-ink text-white' : 'bg-white text-slate-700 ring-1 ring-slate-200'}`}
          >
            {filter.label}
          </button>
        ))}
      </div>
      {notice && <p role="status" className="mt-4 text-sm font-semibold text-green-800">{notice}</p>}
      {reviews.isPending ? (
        <p className="mt-6 text-slate-500">Loading…</p>
      ) : reviews.isLoadingError ? (
        <p role="alert" className="mt-6 text-red-700">{reviews.error.message}</p>
      ) : reviews.data.length === 0 ? (
        <p className="mt-6 text-slate-600">Nothing in this queue.</p>
      ) : (
        <ul className="mt-2 divide-y divide-slate-200">
          {reviews.data.map((review) => (
            <ReviewRow
              key={review.id}
              review={review}
              onDecided={(message) => {
                // The decided review leaves the list with the button that had focus.
                setNotice(message)
                headingRef.current?.focus()
              }}
            />
          ))}
        </ul>
      )}
    </div>
  )
}
