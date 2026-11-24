import { ListingCard } from '../marketplace/listing-card'
import type { Category } from '../marketplace/schemas'
import { useFeaturedListings } from './api'

/**
 * Paid placements, kept apart from the organic results below. Renders nothing
 * when there are none, or if they can't be loaded.
 */
export function FeaturedStrip({ category, className = '' }: { category?: Category; className?: string }) {
  const featured = useFeaturedListings(category)
  if (!featured.data || featured.data.length === 0) return null
  return (
    <section aria-labelledby="featured-heading" className={className}>
      <h2 id="featured-heading" className="font-display text-3xl">Featured</h2>
      <p className="mt-1 text-sm text-slate-500">Sellers pay to appear here. It doesn't change the order of the results.</p>
      <ul className="mt-5 grid gap-5 md:grid-cols-2 xl:grid-cols-3">
        {featured.data.map((l) => (
          <li key={l.id} className="flex">
            <ListingCard listing={l} />
          </li>
        ))}
      </ul>
    </section>
  )
}
