import type { ReactNode } from 'react'
import type { useListings } from './api'
import { ListingCard, ListingCardSkeleton } from './listing-card'

/** The cards of a listings query, with its loading, error, empty and "Show more" states. */
export function ListingGrid({ listings, empty, className = '' }: { listings: ReturnType<typeof useListings>; empty: ReactNode; className?: string }) {
  const items = listings.data?.pages.flatMap((p) => p.listings) ?? []
  return (
    <section className={className} aria-label="Listings">
      {listings.isPending ? (
        <div className="grid gap-5 md:grid-cols-2 xl:grid-cols-3" aria-busy="true">
          {Array.from({ length: 3 }, (_, i) => <ListingCardSkeleton key={i} />)}
        </div>
      ) : listings.isLoadingError ? (
        <p role="alert" className="text-red-700">{listings.error.message}</p>
      ) : items.length === 0 ? (
        empty
      ) : (
        <>
          <ul className="grid gap-5 md:grid-cols-2 xl:grid-cols-3">
            {items.map((l) => <li key={l.id} className="flex"><ListingCard listing={l} /></li>)}
          </ul>
          {listings.isFetchNextPageError && <p role="alert" className="mt-6 text-center text-red-700">{listings.error.message}</p>}
          {listings.hasNextPage && (
            <div className="mt-8 text-center">
              <button
                type="button"
                onClick={() => void listings.fetchNextPage()}
                disabled={listings.isFetchingNextPage}
                className="rounded-lg border border-slate-300 px-5 py-2.5 font-semibold hover:bg-slate-50 disabled:opacity-60"
              >
                {listings.isFetchingNextPage ? 'Loading…' : 'Show more'}
              </button>
            </div>
          )}
        </>
      )}
    </section>
  )
}
