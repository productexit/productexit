import { Link, useParams } from 'react-router'
import { EmptyState } from '../components/empty-state'
import { useCategoryPage, useListings } from '../features/marketplace/api'
import { introParagraphs } from '../features/marketplace/category-intro'
import { useBuyerUpdatesAction, useSellAction, valuationAction } from '../features/marketplace/calls-to-action'
import { emptyFilters } from '../features/marketplace/filters'
import { categoryLabel } from '../features/marketplace/labels'
import { ListingCard, ListingCardSkeleton } from '../features/marketplace/listing-card'
import { categorySchema } from '../features/marketplace/schemas'
import { NotFoundPage } from './not-found-page'
import { FeaturedStrip } from '../features/promotions/featured-strip'
import { SaveSearchButton } from '../features/watch/save-search'

/** /c/<category>: that category's live listings, with an intro paragraph marketing can edit. */
export function CategoryPage() {
  const { category: slug = '' } = useParams()
  const parsed = categorySchema.safeParse(slug)
  if (!parsed.success) return <NotFoundPage />
  return <CategoryView category={parsed.data} />
}

function CategoryView({ category }: { category: ReturnType<typeof categorySchema.parse> }) {
  const page = useCategoryPage(category)
  const filters = { ...emptyFilters, categories: [category] }
  const listings = useListings(filters)
  const items = listings.data?.pages.flatMap((p) => p.listings) ?? []
  const label = page.data?.label ?? categoryLabel(category)

  return (
    <div className="mx-auto max-w-7xl px-6 py-12 lg:px-10">
      <nav aria-label="Breadcrumb">
        <ol className="flex gap-2 text-[15px] text-slate-600">
          <li><Link to="/listings" className="hover:text-ink">Marketplace</Link> /</li>
          <li aria-current="page" className="text-ink">{label}</li>
        </ol>
      </nav>
      <h1 className="font-display mt-6 text-5xl">{label ? `${label} software and SaaS businesses for sale` : ' '}</h1>
      {page.data && (
        <div className="mt-4 max-w-3xl space-y-4 text-lg leading-relaxed text-slate-600">
          {introParagraphs(page.data.intro).map((p, i) => <p key={i}>{p}</p>)}
        </div>
      )}

      <FeaturedStrip category={category} className="mt-10" />

      <section className="mt-10" aria-label="Listings">
        {listings.isPending ? (
          <div className="grid gap-5 md:grid-cols-2 xl:grid-cols-3" aria-busy="true">
            {Array.from({ length: 3 }, (_, i) => <ListingCardSkeleton key={i} />)}
          </div>
        ) : listings.isLoadingError ? (
          <p role="alert" className="text-red-700">{listings.error.message}</p>
        ) : items.length === 0 ? (
          <EmptyCategory label={label} filters={filters} />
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
    </div>
  )
}

/** No live listings in the category: alerts and the digest for buyers, the listing form for sellers. */
function EmptyCategory({ label, filters }: { label: string; filters: typeof emptyFilters }) {
  const updates = useBuyerUpdatesAction('empty_category')
  const sell = useSellAction()
  const name = label && label !== 'Other' ? label : 'this category'
  return (
    <div className="grid gap-5 md:grid-cols-2">
      <EmptyState
        title={name === 'this category' ? 'Hear about new listings here first' : `Hear about new ${name} listings first`}
        headingLevel={2}
        actions={[updates]}
        extra={
          <SaveSearchButton
            filters={filters}
            label={`Alert me about ${name}`}
            className="rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-[15px] font-semibold text-ink hover:border-slate-400"
          />
        }
      >
        <p>
          Nothing in {name} is for sale right now. Save this category as a search and we'll email you when one is listed.{' '}
          <Link to="/listings" className="font-semibold text-brand-700 hover:underline">Browse every category</Link>.
        </p>
      </EmptyState>
      <EmptyState title="Selling a software product?" headingLevel={2} actions={[sell, valuationAction]}>
        <p>Buyers with alerts for {name} are emailed when a new listing matches. See what yours could sell for, or start the listing now.</p>
      </EmptyState>
    </div>
  )
}
