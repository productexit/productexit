import { useState } from 'react'
import { Link } from 'react-router'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import { useIsAdmin } from '../../features/auth/use-is-admin'
import { Stars } from '../../features/reviews/rating'
import { useDecideReview, useReportedReviews } from '../../features/reviews/api'
import type { ReportedReview } from '../../features/reviews/schemas'
import { activityTime } from '../../lib/format'

/** Reviews that people reported. Hiding one removes it from the profile and the rating. */
export function AdminReviewReportsPage() {
  const [status, setStatus] = useState<'open' | 'closed'>('open')
  const reviews = useReportedReviews(status)
  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Review reports</h2>
      <p className="mt-1 text-slate-600">Reviews reported by the person they are about. A hidden review still counts toward deals completed, not the rating.</p>
      <div className="mt-4 flex gap-2" role="group" aria-label="Status">
        {(['open', 'closed'] as const).map((s) => (
          <button
            key={s}
            type="button"
            aria-pressed={status === s}
            onClick={() => setStatus(s)}
            className={`rounded-full border px-3 py-1 text-sm font-semibold ${status === s ? 'border-ink bg-ink text-white' : 'border-slate-300 hover:bg-white'}`}
          >
            {s === 'open' ? 'Open' : 'Closed'}
          </button>
        ))}
      </div>
      <div className="mt-6 space-y-4" aria-live="polite">
        {reviews.isPending ? (
          <p className="text-slate-500 animate-loading">Loading reports…</p>
        ) : reviews.isLoadingError ? (
          <p role="alert" className="text-red-700">{reviews.error.message}</p>
        ) : reviews.data.length === 0 ? (
          <p className="rounded-2xl border border-slate-200 bg-white p-6 text-slate-600">{status === 'open' ? 'No open reports.' : 'Nothing closed yet.'}</p>
        ) : (
          reviews.data.map((r) => <Report key={r.id} r={r} />)
        )}
      </div>
    </div>
  )
}

function Report({ r }: { r: ReportedReview }) {
  const decide = useDecideReview()
  const isAdmin = useIsAdmin()
  const [hiding, setHiding] = useState(false)
  return (
    <article className="rounded-2xl border border-slate-200 bg-white p-6" aria-label={`Review by ${r.reviewerName} about ${r.revieweeName}`}>
      <p className="text-sm text-slate-500">
        <Link to={`/admin/users/${r.reviewerId}`} className="font-semibold text-brand-700">{r.reviewerName}</Link> reviewed{' '}
        <Link to={`/admin/users/${r.revieweeId}`} className="font-semibold text-brand-700">{r.revieweeName}</Link> for {r.listingName} · {activityTime(r.createdAt)}
        {r.hidden && ' · hidden'}
      </p>
      <p className="mt-2 flex items-center gap-2"><Stars value={r.rating} /> <span className="text-sm text-slate-600">Communication {r.communication}/5</span></p>
      {r.body && <p className="mt-2 whitespace-pre-wrap text-[15px]">{r.body}</p>}
      {r.reply && <p className="mt-2 rounded-lg bg-slate-50 p-3 text-[15px]"><strong>Reply:</strong> {r.reply.body}</p>}
      <ul className="mt-3 space-y-1 text-[15px]">
        {r.reports.map((x, i) => (
          <li key={i}><strong>{x.reporterName}</strong> reported it: {x.reason}</li>
        ))}
      </ul>
      {r.hidden && r.hiddenReason && <p className="mt-2 text-sm text-slate-600">Hidden because: {r.hiddenReason}</p>}
      {isAdmin && (
      <div className="mt-4 flex flex-wrap gap-2">
        {r.status === 'open' && (
          <button type="button" disabled={decide.isPending} onClick={() => decide.mutate({ reviewId: r.id, action: 'dismiss' })} className="press rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">Dismiss</button>
        )}
        {!r.hidden && (
          <button type="button" onClick={() => setHiding(true)} className="press rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800">Hide review…</button>
        )}
        {r.hidden && (
          <button type="button" disabled={decide.isPending} onClick={() => decide.mutate({ reviewId: r.id, action: 'unhide' })} className="press rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">Show again</button>
        )}
      </div>
      )}
      <div className="mt-2"><FormError error={decide.error} /></div>
      {hiding && <HideDialog r={r} onClose={() => setHiding(false)} />}
    </article>
  )
}

function HideDialog({ r, onClose }: { r: ReportedReview; onClose: () => void }) {
  const decide = useDecideReview()
  const [reason, setReason] = useState('')
  return (
    <Dialog title={`Hide review by ${r.reviewerName}`} onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          decide.mutate({ reviewId: r.id, action: 'hide', reason: reason.trim() }, { onSuccess: onClose })
        }}
        className="space-y-4"
      >
        <label className="block text-sm font-medium text-slate-700">
          Reason (kept in the audit log)
          <textarea value={reason} onChange={(e) => setReason(e.target.value)} rows={4} maxLength={2000} required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
        </label>
        <FormError error={decide.error} />
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
          <button type="submit" disabled={decide.isPending || reason.trim() === ''} className="press rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800 disabled:opacity-60">Hide review</button>
        </div>
      </form>
    </Dialog>
  )
}
