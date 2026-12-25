import { Link, useParams } from 'react-router'
import { EmptyState } from '../components/empty-state'
import { useListings } from '../features/marketplace/api'
import { BROWSE_PATH } from '../features/marketplace/browse-url'
import { useBuyerUpdatesAction } from '../features/marketplace/calls-to-action'
import { ListingGrid } from '../features/marketplace/listing-grid'
import { SALE_PAGES_ROOT, saleQuestions, salePages, type SalePageContent } from '../features/marketplace/sale-pages'
import { SaveSearchButton } from '../features/watch/save-search'
import { NotFoundPage } from './not-found-page'

const count = new Intl.NumberFormat('en-US')

/** /software-businesses-for-sale and the narrower lists under it. */
export function SalePage() {
  const { list } = useParams()
  const path = list ? `${SALE_PAGES_ROOT}/${list}` : SALE_PAGES_ROOT
  const page = salePages.find((p) => p.path === path)
  if (!page) return <NotFoundPage />
  return <SaleList key={page.path} page={page} />
}

function SaleList({ page }: { page: SalePageContent }) {
  const listings = useListings(page.filters)
  const total = listings.data?.pages[0]?.total ?? 0

  return (
    <div className="mx-auto max-w-7xl px-6 py-12 lg:px-10">
      <h1 className="font-display text-4xl sm:text-5xl">{page.heading}</h1>
      <p className="mt-4 max-w-3xl text-lg leading-relaxed text-slate-600">{page.intro}</p>
      <nav aria-label="More for sale" className="mt-6">
        <ul className="flex flex-wrap gap-x-6 gap-y-2 font-semibold text-brand-700">
          {salePages.filter((p) => p.path !== page.path).map((p) => (
            <li key={p.path}><Link to={p.path} className="hover:underline">{p.heading}</Link></li>
          ))}
          <li><Link to={BROWSE_PATH} className="hover:underline">Search and filter every listing</Link></li>
        </ul>
      </nav>

      <p aria-live="polite" className="mt-10 text-slate-600">
        {total > 0 && `${count.format(total)} ${total === 1 ? 'listing' : 'listings'} for sale now`}
      </p>
      <h2 className="sr-only">Listings</h2>
      <ListingGrid listings={listings} className="mt-4" empty={<NothingListed page={page} />} />

      <section aria-labelledby="questions-heading" className="mt-16 max-w-3xl">
        <h2 id="questions-heading" className="font-display text-3xl">Questions buyers ask</h2>
        {[...page.questions, ...saleQuestions].map((q) => (
          <div key={q.question} className="mt-7">
            <h3 className="text-lg font-bold">{q.question}</h3>
            <p className="mt-1.5 leading-relaxed text-slate-600">{q.answer}</p>
          </div>
        ))}
      </section>
    </div>
  )
}

function NothingListed({ page }: { page: SalePageContent }) {
  const updates = useBuyerUpdatesAction('empty_category')
  return (
    <EmptyState
      title="Nothing here is for sale right now."
      headingLevel={2}
      actions={[updates]}
      extra={
        <SaveSearchButton
          filters={page.filters}
          label="Alert me about new listings"
          className="rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-[15px] font-semibold text-ink hover:border-slate-400"
        />
      }
    >
      <p>Save this search and we'll email you when a listing matches.</p>
    </EmptyState>
  )
}
