import { useId, useRef } from 'react'
import { Navigate, useSearchParams } from 'react-router'
import { EmptyState } from '../components/empty-state'
import { useDisplayCurrency } from '../features/currency/use-display-currency'
import { ActiveFilters } from '../features/marketplace/active-filters'
import { LISTINGS_PAGE_SIZE, useListingFacets, useListingsPage } from '../features/marketplace/api'
import { browseUrl, readPage } from '../features/marketplace/browse-url'
import { listingsEmptyKind, useSellAction } from '../features/marketplace/calls-to-action'
import { FilterSidebar } from '../features/marketplace/filter-sidebar'
import { clearFilters, filterChips } from '../features/marketplace/filter-chips'
import { readFilters, writeFilters, type MarketplaceFilters } from '../features/marketplace/filters'
import { HeroSearch } from '../features/marketplace/hero-search'
import { kindOf, sortSuits, withKind, type ListingKind } from '../features/marketplace/kind'
import { KindTabs } from '../features/marketplace/kind-tabs'
import { listingSorts, sortLabel } from '../features/marketplace/labels'
import { ListingCard, ListingCardSkeleton } from '../features/marketplace/listing-card'
import { NoSupply } from '../features/marketplace/no-supply'
import { Pagination } from '../features/marketplace/pagination'
import { listingSortSchema } from '../features/marketplace/schemas'
import { DigestPanel } from '../features/newsletter/digest-form'
import { usePublicSettings } from '../features/platform/api'
import { WaitlistPanel } from '../features/waitlist/waitlist-panel'
import { SaveSearchButton } from '../features/watch/save-search'

const count = new Intl.NumberFormat('en-US')

function heading(kind: ListingKind, channels: boolean): string {
  switch (kind) {
    case 'all':
      return channels ? 'Software and YouTube channels for sale' : 'Software for sale'
    case 'software':
      return 'Software for sale'
    case 'channel':
      return 'YouTube channels for sale'
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

/** /listings: every listing, with search, filters and numbered pages, all kept in the URL. No account needed. */
export function BrowsePage() {
  const settings = usePublicSettings()
  if (settings.data?.waitlistMode) return <WaitlistPanel />
  return <Browse channelsOn={settings.data?.channelListingsEnabled ?? false} />
}

function Browse({ channelsOn }: { channelsOn: boolean }) {
  const [params, setParams] = useSearchParams()
  const readFromUrl = readFilters(params)
  const page = readPage(params)
  // Prices are shown in the viewer's currency unless the URL names one.
  const displayCurrency = useDisplayCurrency()
  const filters = { ...readFromUrl, currency: readFromUrl.currency ?? displayCurrency ?? null }
  const kind = kindOf(filters.assetTypes)
  const channels = channelsOn || filters.assetTypes.includes('social_channel')
  const sortId = useId()
  const countRef = useRef<HTMLParagraphElement>(null)

  const invalidRange = filters.minPrice !== null && filters.maxPrice !== null && filters.minPrice > filters.maxPrice
  const listings = useListingsPage(filters, { page, enabled: !invalidRange })
  const facets = useListingFacets()

  // Any change starts again at page 1. Keep the scroll position; filtering is not a navigation.
  const update = (next: MarketplaceFilters) => setParams(writeFilters(next), { preventScrollReset: true })

  const items = listings.data?.listings ?? []
  const total = listings.data?.total
  const pages = Math.ceil((total ?? 0) / LISTINGS_PAGE_SIZE)
  // Settled empty results only: not while loading, failing, or with a bad price range.
  const settled = !invalidRange && listings.isSuccess && !listings.isPlaceholderData
  if (settled && page > 1 && items.length === 0) return <Navigate to={browseUrl(readFromUrl, Math.max(1, Math.min(pages, page - 1)))} replace />
  // A filtered view with nothing in it isn't worth a search result (Google calls it a soft 404).
  const emptyView = settled && total === 0 && params.size > 0
  const noSupply = settled && listingsEmptyKind(filters, items.length) === 'no_supply'

  const boundsCurrency = filters.currency ?? 'USD'
  const used = filterChips(filters, boundsCurrency).length
  const sidebar = (
    <FilterSidebar filters={filters} onChange={update} displayCurrency={displayCurrency} techStacks={facets.data?.techStacks.map((t) => t.name) ?? []} />
  )

  return (
    <div className="mx-auto max-w-7xl px-6 py-10 lg:px-10 lg:py-14">
      {emptyView && <meta name="robots" content="noindex" />}
      <h1 className="font-display text-4xl sm:text-5xl">{heading(kind, channels)}</h1>
      {noSupply ? <NoSupply /> : (
        <>
          <HeroSearch className="mt-7" />
          {channels && <div className="mt-4"><KindTabs value={kind} onChange={(next) => update(withKind(filters, next))} /></div>}

          <div className="mt-8 grid gap-x-10 gap-y-6 lg:grid-cols-[17rem_1fr]">
            <aside aria-label="Filters">
              {/* Collapsible on small screens, always open on desktop. */}
              <details className="group rounded-xl border border-slate-200 p-4 lg:hidden">
                <summary className="cursor-pointer font-semibold select-none">Filters{used > 0 && ` (${used})`}</summary>
                <div className="mt-5">{sidebar}</div>
              </details>
              <div className="hidden lg:block">{sidebar}</div>
            </aside>

            <section aria-label="Results" className="min-w-0">
              <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
                <p ref={countRef} tabIndex={-1} aria-live="polite" className="scroll-mt-24 text-slate-600 focus:outline-none">
                  {invalidRange || total === undefined ? ' ' : resultCount(total, page, items.length)}
                </p>
                <div className="flex flex-wrap items-center gap-3">
                  <SaveSearchButton filters={filters} />
                  <label htmlFor={sortId} className="text-sm text-slate-500">Sort by</label>
                  <select
                    id={sortId}
                    value={filters.sort}
                    onChange={(e) => {
                      const sort = listingSortSchema.safeParse(e.target.value)
                      if (sort.success) update({ ...filters, sort: sort.data })
                    }}
                    className="rounded-lg border border-slate-300 bg-white py-2.5 pr-8 pl-4 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
                  >
                    {listingSorts.filter((s) => s === filters.sort || sortSuits(kind, s)).map((s) => <option key={s} value={s}>{sortLabel(s)}</option>)}
                  </select>
                </div>
              </div>
              <div className="mt-4 empty:hidden">
                <ActiveFilters filters={filters} currency={boundsCurrency} onChange={update} onEmptied={() => countRef.current?.focus()} />
              </div>

              <div className="mt-5">
                {invalidRange ? (
                  <p className="rounded-xl border border-dashed border-slate-300 p-10 text-center text-slate-600">Fix the price range to see results.</p>
                ) : listings.isPending ? (
                  <div className="grid gap-5 md:grid-cols-2" aria-busy="true" aria-label="Loading listings">
                    {Array.from({ length: 4 }, (_, i) => <ListingCardSkeleton key={i} />)}
                  </div>
                ) : listings.isLoadingError ? (
                  <div role="alert" className="rounded-xl border border-red-200 bg-red-50 p-8 text-center">
                    <p className="font-semibold text-red-800">We couldn't load listings.</p>
                    <p className="mt-1 text-sm text-red-700">{listings.error.message}</p>
                    <button
                      type="button"
                      onClick={() => void listings.refetch()}
                      className="mt-4 rounded-lg bg-white px-4 py-2 text-sm font-semibold text-red-800 ring-1 ring-red-200 hover:bg-red-100"
                    >
                      Try again
                    </button>
                  </div>
                ) : items.length === 0 ? (
                  <NoMatch filters={filters} narrowed={used > 0} onClear={() => update(clearFilters(filters))} />
                ) : (
                  <>
                    <ul className={`grid gap-5 transition-opacity duration-200 md:grid-cols-2 ${listings.isPlaceholderData ? 'opacity-60' : ''}`}>
                      {items.map((listing, i) => (
                        <li key={listing.id} className="flex animate-enter" style={{ animationDelay: `${Math.min(i, 6) * 40}ms` }}>
                          <ListingCard listing={listing} />
                        </li>
                      ))}
                    </ul>
                    <Pagination
                      page={page}
                      pages={pages}
                      href={(n) => browseUrl(readFromUrl, n)}
                      onNavigate={() => {
                        countRef.current?.focus({ preventScroll: true })
                        countRef.current?.scrollIntoView?.({ block: 'start' })
                      }}
                    />
                  </>
                )}
              </div>
            </section>
          </div>
          <DigestPanel source="marketplace" title="Don’t see the right one?" className="mt-14">
            We’ll email you the week’s new listings every Monday. No account needed.
          </DigestPanel>
        </>
      )}
    </div>
  )
}

/** "18 listings", or "25–48 of 200 listings" once there is more than one page. */
function resultCount(total: number, page: number, shown: number): string {
  const all = `${count.format(total)} ${total === 1 ? 'listing' : 'listings'}`
  if (total <= LISTINGS_PAGE_SIZE || shown === 0) return all
  const first = (page - 1) * LISTINGS_PAGE_SIZE + 1
  return `${count.format(first)}–${count.format(first + shown - 1)} of ${all}`
}

function NoMatch({ filters, narrowed, onClear }: { filters: MarketplaceFilters; narrowed: boolean; onClear: () => void }) {
  const sell = useSellAction('List your channel')
  if (!narrowed && kindOf(filters.assetTypes) === 'channel') {
    return (
      <EmptyState
        title="No YouTube channels are listed right now."
        headingLevel={2}
        actions={[sell]}
        extra={<SaveSearchButton filters={filters} label="Alert me about channels" />}
      >
        <p>Run one? List it and it's among the first that buyers see here. Looking for one? We'll email you when a channel is listed.</p>
      </EmptyState>
    )
  }
  return (
    <EmptyState
      title="No listings match these filters."
      headingLevel={2}
      extra={
        <>
          <SaveSearchButton
            filters={filters}
            label="Save this search"
            className="press rounded-lg bg-ink px-4 py-2.5 text-[15px] font-semibold text-white hover:bg-ink-soft"
          />
          {narrowed && (
            <button
              type="button"
              onClick={onClear}
              className="rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-[15px] font-semibold text-ink hover:border-slate-400"
            >
              Clear all filters
            </button>
          )}
        </>
      }
    >
      <p>Save this search and we'll email you when a listing matches, or widen the filters.</p>
    </EmptyState>
  )
}
