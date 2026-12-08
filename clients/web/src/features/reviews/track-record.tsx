import { useState } from 'react'
import { shortDate } from '../../lib/format'
import { useProfileReviewPages } from './api'
import { responseTimeLabel } from './format'
import { RatingSummary } from './rating'
import { ReviewCard } from './review-card'
import type { Review, TrackRecord } from './schemas'

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="text-sm text-slate-500">{label}</dt>
      <dd className="font-semibold">{children}</dd>
    </div>
  )
}

/** The verified history on a public profile: deals, volume band, rating, response time and reviews. */
export function TrackRecordSection({ userId, track, reviews, proofOfFunds, mine = false }: { userId: string; track: TrackRecord; reviews: Review[]; proofOfFunds: boolean; mine?: boolean }) {
  const [more, setMore] = useState(false)
  const pages = useProfileReviewPages(userId, more)
  const shown = new Set(reviews.map((r) => r.id))
  const extra = (pages.data?.pages ?? []).flatMap((p) => p.reviews).filter((r) => !shown.has(r.id))
  const all = [...reviews, ...extra]
  const hasMore = more ? pages.hasNextPage || pages.isFetching : all.length < track.ratingCount
  const deals = track.dealsAsBuyer + track.dealsAsSeller
  return (
    <section className="mt-8" aria-labelledby="track-heading">
      <h2 id="track-heading" className="text-lg font-bold">Track record on Product Exit</h2>
      <dl className="mt-3 grid grid-cols-2 gap-4 rounded-xl border border-slate-200 bg-white p-5 sm:grid-cols-3">
        <Fact label="Deals as seller"><span className="font-mono">{track.dealsAsSeller}</span></Fact>
        <Fact label="Deals as buyer"><span className="font-mono">{track.dealsAsBuyer}</span></Fact>
        <Fact label="Deal volume">{track.volumeBand ? `${track.volumeBand} total` : 'None yet'}</Fact>
        <Fact label="Rating"><RatingSummary average={track.ratingAverage} count={track.ratingCount} /></Fact>
        <Fact label="First reply to inquiries">
          {track.medianResponseSeconds === null ? 'No data yet' : `${responseTimeLabel(track.medianResponseSeconds)} (median, 90 days)`}
        </Fact>
        {proofOfFunds && <Fact label="Funds"><span className="text-emerald-800">✓ Proof of funds verified</span></Fact>}
      </dl>
      {deals > 0 && track.recentDeals.length > 0 && (
        <>
          <h3 className="mt-5 font-semibold">Completed deals</h3>
          <ul className="mt-2 space-y-1 text-slate-700">
            {track.recentDeals.map((d, i) => (
              <li key={i}>
                {d.role === 'seller' ? 'Sold' : 'Bought'} {d.listingName} · {shortDate(d.completedAt)}
              </li>
            ))}
          </ul>
        </>
      )}
      <h3 className="mt-5 font-semibold">Reviews</h3>
      {all.length === 0 ? (
        <p className="mt-2 text-slate-600">No reviews yet. Both sides review each other after a deal completes.</p>
      ) : (
        <div className="mt-2 space-y-3">
          {all.map((r) => <ReviewCard key={r.id} review={r} mine={mine} />)}
        </div>
      )}
      {pages.isError && <p role="alert" className="mt-2 text-sm text-red-700">Could not load more reviews.</p>}
      {hasMore && (
        <button
          type="button"
          disabled={pages.isFetching}
          onClick={() => (more ? void pages.fetchNextPage() : setMore(true))}
          className="mt-3 rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium hover:bg-slate-50 disabled:opacity-60"
        >
          {pages.isFetching ? 'Loading…' : 'Show more'}
        </button>
      )}
    </section>
  )
}
