import { Link, useParams } from 'react-router'
import { useCategoryPage, useListings } from '../features/marketplace/api'
import { emptyFilters } from '../features/marketplace/filters'
import { ListingCard, ListingCardSkeleton } from '../features/marketplace/listing-card'
import { categorySchema } from '../features/marketplace/schemas'
import { NotFoundPage } from './not-found-page'
import { FeaturedStrip } from '../features/promotions/featured-strip'

/** /c/<category>: that category's live listings, with an intro paragraph marketing can edit. */
export function CategoryPage() {
  const { category: slug = '' } = useParams()
  const parsed = categorySchema.safeParse(slug)
  if (!parsed.success) return <NotFoundPage />
  return <CategoryView category={parsed.data} />
}

function CategoryView({ category }: { category: ReturnType<typeof categorySchema.parse> }) {
  const page = useCategoryPage(category)
  const listings = useListings({ ...emptyFilters, categories: [category] })
  const items = listings.data?.pages.flatMap((p) => p.listings) ?? []
  const label = page.data?.label ?? ''

  return (
    <div className="mx-auto max-w-7xl px-6 py-12 lg:px-10">
      <nav aria-label="Breadcrumb">
        <ol className="flex gap-2 text-[15px] text-slate-600">
          <li><Link to="/" className="hover:text-ink">Marketplace</Link> /</li>
          <li aria-current="page" className="text-ink">{label}</li>
        </ol>
      </nav>
      <h1 className="font-display mt-6 text-5xl">{label ? `${label} software and SaaS businesses for sale` : ' '}</h1>
      {page.data && <p className="mt-4 max-w-3xl text-lg leading-relaxed text-slate-600">{page.data.intro}</p>}

      <FeaturedStrip category={category} className="mt-10" />

      <section className="mt-10" aria-label="Listings">
        {listings.isPending ? (
          <div className="grid gap-5 md:grid-cols-2 xl:grid-cols-3" aria-busy="true">
            {Array.from({ length: 3 }, (_, i) => <ListingCardSkeleton key={i} />)}
          </div>
        ) : listings.isError ? (
          <p role="alert" className="text-red-700">{listings.error.message}</p>
        ) : items.length === 0 ? (
          <p className="rounded-xl border border-dashed border-slate-300 p-10 text-center text-slate-600">
            Nothing is listed in {label || 'this category'} right now. <Link to="/" className="font-semibold text-brand-700">Browse everything</Link>.
          </p>
        ) : (
          <>
            <ul className="grid gap-5 md:grid-cols-2 xl:grid-cols-3">
              {items.map((l) => <li key={l.id} className="flex"><ListingCard listing={l} /></li>)}
            </ul>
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
    </div>
  )
}
