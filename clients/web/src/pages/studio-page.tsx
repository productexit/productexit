import type { MouseEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { formatCount, money } from '../lib/format'
import { useNow } from '../lib/use-now'
import { useStudioListings, useStudioProducts } from '../features/studio/api'
import { assetTypeLabel } from '../features/marketplace/labels'
import { columnLabel, listingStatusLabel, listingStatusTone } from '../features/studio/labels'
import { SellerOnboarding } from '../features/onboarding/panel'
import { DeleteListingButton } from '../features/studio/delete-listing'
import { ListingStats, PastListings } from '../features/studio/listing-history'
import type { ListingStatus, StudioColumn, StudioProductCard } from '../features/studio/schemas'

function columnRank(c: StudioColumn): number {
  switch (c) {
    case 'listed':
      return 0
    case 'post_revenue':
      return 1
    case 'pre_revenue':
      return 2
    case 'building':
      return 3
    default: {
      const exhaustive: never = c
      return exhaustive
    }
  }
}

/** Sold and withdrawn listings live in the history section. */
function inProgress(p: StudioProductCard): boolean {
  switch (p.listingStatus) {
    case 'sold':
    case 'withdrawn':
      return false
    case null:
    case 'draft':
    case 'published':
    case 'under_offer':
    case 'ended':
    case 'pending_review':
    case 'removed':
      return true
    default: {
      const exhaustive: never = p.listingStatus
      return exhaustive
    }
  }
}

function snapshot(p: StudioProductCard): string | null {
  const currency = p.currency ?? 'USD'
  switch (p.column) {
    case 'listed':
      if (p.listingType === 'auction') {
        if (p.listingStatus === 'ended') return p.bidCount > 0 ? `Ended · high bid ${money(p.currentBidCents ?? 0, currency)}` : 'Ended · no bids'
        return p.currentBidCents !== null
          ? `${money(p.currentBidCents, currency)} bid · ${p.bidCount} ${p.bidCount === 1 ? 'bid' : 'bids'}`
          : `Auction · opens at ${money(p.askingPriceCents ?? 0, currency)}`
      }
      return p.askingPriceCents !== null ? `${money(p.askingPriceCents, currency)} asking` : null
    case 'post_revenue':
      return p.mrrCents !== null
        ? [`${money(p.mrrCents, currency)} ${p.assetType === 'social_channel' ? 'a month' : 'MRR'}`, p.payingCustomers !== null && `${p.payingCustomers} customers`].filter(Boolean).join(' · ')
        : null
    case 'pre_revenue':
      return p.traction ? `${formatCount(p.traction.value)} ${p.traction.label.toLowerCase()}` : null
    case 'building':
      return p.commitCount !== null ? `${formatCount(p.commitCount)} commits` : null
    default: {
      const exhaustive: never = p.column
      return exhaustive
    }
  }
}

function statusLabel(status: ListingStatus | null): string {
  if (status === null) return 'Not started'
  return listingStatusLabel(status)
}

function ListingRow({ product }: { product: StudioProductCard }) {
  const navigate = useNavigate()
  const href = `/studio/listings/${product.id}`
  const signal = snapshot(product)
  const openRow = (event: MouseEvent<HTMLTableRowElement>) => {
    if ((event.target as HTMLElement).closest('a,button')) return
    navigate(href)
  }

  return (
    <tr onClick={openRow} className="cursor-pointer border-b border-slate-200 last:border-0 hover:bg-slate-50">
      <th scope="row" className="py-4 pr-4 pl-7 text-left font-normal">
        <Link to={href} className="text-lg font-semibold tracking-tight hover:text-brand-700">{product.name}</Link>
        {product.assetType !== 'web_app' && <p className="mt-0.5 text-xs font-semibold text-slate-600">{assetTypeLabel(product.assetType)}</p>}
        {product.tagline && <p className="mt-0.5 text-sm text-slate-500">{product.tagline}</p>}
      </th>
      <td className="px-4 py-4 text-slate-700">{columnLabel(product.column)}</td>
      <td className="px-4 py-4">
        <span className={`whitespace-nowrap rounded-full px-2.5 py-0.5 text-sm font-semibold ${product.listingStatus ? listingStatusTone(product.listingStatus) : 'bg-slate-100 text-slate-600'}`}>
          {statusLabel(product.listingStatus)}
        </span>
      </td>
      <td className="px-4 py-4 font-mono text-sm">{signal ?? '—'}</td>
      <td className="px-4 py-4 font-mono text-sm">{product.readyCount}/{product.readyTotal}</td>
      <td className="px-4 py-4 text-sm">
        {product.traffic ? (
          <Link to={`${href}?tab=analytics`} className="block whitespace-nowrap hover:text-brand-700">
            <span className="font-mono">{formatCount(product.traffic.views7d)}</span> views
            <span className="block text-slate-500">
              <span className="font-mono">{formatCount(product.traffic.watchers)}</span> watching
              {product.traffic.newWatchers7d > 0 && ` (+${product.traffic.newWatchers7d})`}
            </span>
          </Link>
        ) : (
          <span className="text-slate-400">—</span>
        )}
      </td>
      <td className="px-4 py-4 text-sm">
        {product.activeDealId ? (
          <Link to={`/deals/${product.activeDealId}`} className="font-semibold text-brand-600 hover:text-brand-800">Deal in progress</Link>
        ) : product.pendingOffers > 0 ? (
          <span className="font-semibold text-orange-700">{product.pendingOffers} {product.pendingOffers === 1 ? 'offer' : 'offers'}</span>
        ) : (
          <span className="text-slate-400">—</span>
        )}
      </td>
      <td className="py-4 pr-7 pl-4">
        <DeleteListingButton productId={product.id} name={product.name} blockedReason={product.deleteBlockedReason} compact />
      </td>
    </tr>
  )
}

/** Studio → Listings: a table of everything still in progress. A row opens that listing. */
export function StudioPage() {
  const navigate = useNavigate()
  const products = useStudioProducts()
  const listings = useStudioListings()
  const now = useNow(30_000)
  const rows = [...(products.data ?? [])].filter(inProgress).sort((a, b) => columnRank(a.column) - columnRank(b.column))

  return (
    <div>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="font-display text-5xl">Listings</h1>
          <p className="mt-2 text-lg text-slate-600">Track each SaaS from first draft to sale. Open one to finish its readiness checklist.</p>
        </div>
        <button type="button" onClick={() => navigate('/studio/listings/new')} className="rounded-xl bg-ink px-5 py-3 font-semibold text-white hover:bg-ink-soft">
          New Listing
        </button>
      </div>

      <SellerOnboarding />

      {products.isPending ? (
        <p className="mt-10 text-slate-500 animate-loading">Loading your listings…</p>
      ) : products.isLoadingError ? (
        <p role="alert" className="mt-10 text-red-700">{products.error.message}</p>
      ) : (
        <>
          {listings.data && listings.data.length > 0 && <ListingStats listings={listings.data} />}
          <div className="relative mt-8 overflow-x-auto rounded-2xl border border-slate-200 bg-white">
            {rows.length === 0 ? (
              <div className="px-7 py-10">
                {(products.data ?? []).length === 0 ? (
                  <>
                    <h2 className="text-2xl font-bold tracking-tight">Create your first listing</h2>
                    <p className="mt-2 text-slate-600">Paste your SaaS's website and we'll fill in what we can, or enter the details yourself.</p>
                    <div className="mt-5 flex flex-wrap items-center gap-4">
                      <button type="button" onClick={() => navigate('/studio/listings/new')} className="rounded-xl bg-ink px-5 py-3 font-semibold text-white hover:bg-ink-soft">
                        New Listing
                      </button>
                      <Link to="/valuation" className="font-semibold text-brand-700 hover:underline">Not sure of the price? Value your business</Link>
                    </div>
                  </>
                ) : (
                  <p className="text-slate-600">Nothing in progress. Finished listings are below.</p>
                )}
              </div>
            ) : (
              <table className="w-full text-left text-[15px]">
                <caption className="sr-only">Your listings</caption>
                <thead className="text-sm text-slate-500">
                  <tr className="border-b border-slate-200">
                    <th scope="col" className="py-3 pr-4 pl-7 font-normal">Listing</th>
                    <th scope="col" className="px-4 py-3 font-normal">Stage</th>
                    <th scope="col" className="px-4 py-3 font-normal">Status</th>
                    <th scope="col" className="px-4 py-3 font-normal">Snapshot</th>
                    <th scope="col" className="px-4 py-3 font-normal">Ready</th>
                    <th scope="col" className="px-4 py-3 font-normal">Last 7 days</th>
                    <th scope="col" className="px-4 py-3 font-normal">Activity</th>
                    <th scope="col" className="py-3 pr-7 pl-4 font-normal"><span className="sr-only">Actions</span></th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((p) => <ListingRow key={p.id} product={p} />)}
                </tbody>
              </table>
            )}
          </div>
          {listings.data && <PastListings listings={listings.data} now={now} />}
        </>
      )}
    </div>
  )
}
