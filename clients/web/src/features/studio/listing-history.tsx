import { Link } from 'react-router'
import { Stat } from '../../components/stat'
import { money, shortDate } from '../../lib/format'
import { listingTypeLabel } from '../marketplace/labels'
import { listingStatusLabel, listingStatusTone } from './labels'
import type { ListingStatus, StudioListingRow } from './schemas'

/** Sold and withdrawn listings are history; everything else is on the board. */
function isPast(status: ListingStatus): boolean {
  switch (status) {
    case 'sold':
    case 'withdrawn':
      return true
    case 'draft':
    case 'published':
    case 'under_offer':
    case 'ended':
    case 'pending_review':
    case 'removed':
      return false
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

/** Live / under offer / sold / open offers across all the seller's listings. */
export function ListingStats({ listings }: { listings: StudioListingRow[] }) {
  const count = (s: ListingStatus) => listings.filter((l) => l.status === s).length
  return (
    <dl className="mt-8 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <Stat label="Live" value={count('published')} />
      <Stat label="Under offer" value={count('under_offer')} />
      <Stat label="Sold" value={count('sold')} />
      <Stat label="Open offers" value={listings.reduce((n, l) => n + l.pendingOffers, 0)} />
    </dl>
  )
}

/** productSold: the product is the buyer's now, so its Studio page isn't the seller's to open. */
function PastRow({ listing: l, productSold, now }: { listing: StudioListingRow; productSold: boolean; now: Date }) {
  const href = !productSold ? `/studio/listings/${l.productId}` : l.dealId ? `/deals/${l.dealId}` : null
  const price = l.currentBidCents ?? l.askingPriceCents
  return (
    <li className="flex flex-wrap items-center gap-x-6 gap-y-3 py-5">
      <div className="min-w-0 flex-1 basis-60">
        <div className="flex flex-wrap items-center gap-2">
          {href ? (
            <Link to={href} className="text-lg font-semibold hover:text-brand-700">{l.productName}</Link>
          ) : (
            <span className="text-lg font-semibold">{l.productName}</span>
          )}
          <span className={`rounded-full px-2.5 py-0.5 text-sm font-semibold ${listingStatusTone(l.status)}`}>{listingStatusLabel(l.status)}</span>
        </div>
        <p className="mt-0.5 text-sm text-slate-500">
          {listingTypeLabel(l.listingType)} · {l.publishedAt ? `listed ${shortDate(l.publishedAt, now)}` : `started ${shortDate(l.createdAt, now)}`}
        </p>
      </div>
      <div className="w-44">
        <p className="text-sm text-slate-500">{l.listingType === 'auction' && l.currentBidCents !== null ? 'High bid' : 'Asking'}</p>
        <p className="font-mono text-lg">{money(price, l.currency)}</p>
      </div>
      <div className="w-32">
        <p className="text-sm text-slate-500">{l.offerCount === 0 ? 'No offers' : `${l.offerCount} ${l.offerCount === 1 ? 'offer' : 'offers'}`}</p>
      </div>
      {l.dealId && (
        <Link to={`/deals/${l.dealId}`} className="text-[15px] font-semibold text-brand-600 hover:text-brand-800">Deal room</Link>
      )}
    </li>
  )
}

/** Listings that are finished: sold or withdrawn. */
export function PastListings({ listings, now }: { listings: StudioListingRow[]; now: Date }) {
  const past = listings.filter((l) => isPast(l.status))
  if (past.length === 0) return null
  const sold = new Set(past.filter((l) => l.status === 'sold').map((l) => l.productId))
  return (
    <section aria-labelledby="past-listings" className="mt-8 rounded-2xl border border-slate-200 bg-white px-7 py-5">
      <h2 id="past-listings" className="text-2xl font-bold tracking-tight">Past listings</h2>
      <ul className="divide-y divide-slate-200">
        {past.map((l) => <PastRow key={l.id} listing={l} productSold={sold.has(l.productId)} now={now} />)}
      </ul>
    </section>
  )
}
