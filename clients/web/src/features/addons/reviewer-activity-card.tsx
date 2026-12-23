import { useReviewerActivity } from './api'
import { longDateTime } from '../../lib/format'

/** Studio: every view or download a Product Exit reviewer made in this data room. */
export function ReviewerActivityCard({ productId }: { productId: string }) {
  const activity = useReviewerActivity(productId)
  return (
    <section aria-labelledby="reviewer-activity-heading" className="space-y-3 rounded-2xl border border-slate-200 bg-white p-6">
      <h2 id="reviewer-activity-heading" className="text-lg font-bold">Reviewer activity</h2>
      <p className="text-sm text-slate-600">Every file a Product Exit reviewer opened in your data room, and when.</p>
      {activity.isPending && <p className="text-sm text-slate-500 animate-loading">Loading…</p>}
      {activity.isLoadingError && <p role="alert" className="text-sm text-red-700">{activity.error.message}</p>}
      {activity.data?.items.length === 0 && <p className="text-sm text-slate-600">No reviewer activity yet.</p>}
      {activity.data && activity.data.items.length > 0 && (
        <ul className="space-y-1 text-sm">
          {activity.data.items.map((a, i) => (
            <li key={i}>
              {longDateTime(a.createdAt)} · {a.reviewer} {a.action === 'download' ? 'downloaded' : 'viewed'} {a.file}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
