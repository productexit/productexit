import { EmptyState } from '../components/empty-state'
import { ListingCard } from '../features/marketplace/listing-card'
import { useWatchlist } from '../features/watch/api'

/** Listings the signed-in user watches. Sold and withdrawn ones stay, greyed out. */
export function WatchlistPage() {
  const list = useWatchlist()
  return (
    <div className="mx-auto max-w-7xl px-6 py-12 lg:px-10">
      <h1 className="font-display text-4xl">Watchlist</h1>
      <p className="mt-2 text-slate-600">We tell you when the price drops, an auction is ending, or a listing is under offer or sold.</p>
      <div className="mt-8" aria-live="polite">
        {list.isPending ? (
          <p className="text-slate-500 animate-loading">Loading…</p>
        ) : list.isLoadingError ? (
          <p role="alert" className="text-red-700">{list.error.message}</p>
        ) : list.data.length === 0 ? (
          <EmptyState
            title="You're not watching anything yet"
            headingLevel={2}
            actions={[{ to: '/', label: 'Browse listings' }, { to: '/account/saved-searches', label: 'Your saved searches' }]}
          >
            <p>Tap the heart on a listing to follow it here. To hear about listings that aren't up yet, save a search instead.</p>
          </EmptyState>
        ) : (
          <ul className="grid gap-5 md:grid-cols-2 xl:grid-cols-3">
            {list.data.map((l) => {
              const gone = l.status === 'sold' || l.status === 'withdrawn'
              return (
                <li key={l.id} className={`relative flex ${gone ? 'opacity-60 grayscale' : ''}`}>
                  <ListingCard listing={l} />
                  {l.status !== 'published' && (
                    <span className="absolute top-3 right-14 rounded-full bg-ink px-2.5 py-0.5 text-xs font-semibold text-white">
                      {statusText(l.status)}
                    </span>
                  )}
                </li>
              )
            })}
          </ul>
        )}
      </div>
    </div>
  )
}

function statusText(status: string): string {
  switch (status) {
    case 'sold':
      return 'Sold'
    case 'withdrawn':
      return 'Withdrawn'
    case 'under_offer':
      return 'Under offer'
    case 'ended':
      return 'Auction ended'
    default:
      return status
  }
}
