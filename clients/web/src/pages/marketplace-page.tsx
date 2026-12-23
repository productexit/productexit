import { useId, type ComponentType, type SVGProps } from 'react'
import { Link, useSearchParams } from 'react-router'
import { EmptyState } from '../components/empty-state'
import { DocumentIcon, LockIcon, ShieldCheckIcon, TransferIcon } from '../components/icons'
import { useAuth } from '../features/auth/auth-context'
import { LISTINGS_PAGE_SIZE, useListingFacets, useListings } from '../features/marketplace/api'
import { listingsEmptyKind, useBuyerUpdatesAction, useSellAction, valuationAction } from '../features/marketplace/calls-to-action'
import { FilterSidebar } from '../features/marketplace/filter-sidebar'
import { useDisplayCurrency } from '../features/currency/use-display-currency'
import { HeroSearch } from '../features/marketplace/hero-search'
import { emptyFilters, readFilters, writeFilters, type MarketplaceFilters } from '../features/marketplace/filters'
import { listingSorts, sortLabel, stageLabel } from '../features/marketplace/labels'
import { ListingCard, ListingCardSkeleton } from '../features/marketplace/listing-card'
import { listingSortSchema, type Stage } from '../features/marketplace/schemas'
import { BuyerOnboarding } from '../features/onboarding/panel'
import { FeaturedStrip } from '../features/promotions/featured-strip'
import { SaveSearchButton } from '../features/watch/save-search'
import { WaitlistPanel } from '../features/waitlist/waitlist-panel'
import { formatBps, usePublicSettings } from '../features/platform/api'
import { HERO_EYEBROW, HERO_SCOPE } from '../lib/positioning'

const steps = [
  { title: 'Build', body: 'Connect your repo and track your SaaS from first commit in your Studio.' },
  { title: 'Validate', body: 'Link Stripe, Paddle, Dodo Payments or your waitlist so buyers see verified MRR, churn and growth, not screenshots.' },
  { title: 'Sell & hand over', body: 'Escrow, standard contracts and a transfer checklist for every asset, from repo and Stripe to registrar.' },
]

const stageTabs: { value: Stage | null; label: string }[] = [
  { value: null, label: 'All stages' },
  { value: 'post_revenue', label: stageLabel('post_revenue') },
  { value: 'pre_revenue', label: stageLabel('pre_revenue') },
]

function Hero() {
  const auth = useAuth()
  const sellHref = auth.status === 'authenticated' ? '/studio' : '/signup'

  return (
    <section className="bg-ink text-white">
      <div className="mx-auto grid max-w-7xl gap-12 px-6 py-20 lg:grid-cols-[1.25fr_1fr] lg:items-center lg:px-10 lg:py-24">
        <div>
          <p className="font-mono text-xs tracking-[0.18em] text-brand-300 uppercase">
            {HERO_EYEBROW}
          </p>
          <h1 className="font-display mt-6 text-5xl leading-[1.02] sm:text-6xl">
            Goodbye software.
            <br />
            Hello software.
          </h1>
          <p className="mt-7 max-w-2xl text-lg leading-relaxed text-slate-300">
            {HERO_SCOPE} List yours pre-revenue or post-revenue; buyers pay into
            escrow, you hand over code, infrastructure, subscriptions and customers through a guided checklist, and funds
            release when they confirm.
          </p>
          <HeroSearch />
          <div className="mt-6 flex flex-wrap gap-3">
            <a
              href="#listings"
              className="press rounded-lg bg-white px-5 py-3 font-semibold text-ink hover:bg-slate-200"
            >
              Browse products
            </a>
            <Link
              to={sellHref}
              className="press rounded-lg border border-white/25 px-5 py-3 font-semibold text-white hover:bg-white/10"
            >
              List your product
            </Link>
          </div>
        </div>

        <ol id="how-it-works" className="scroll-mt-24 divide-y divide-white/10 rounded-2xl border border-white/10 bg-white/[0.02]">
          {steps.map((step, i) => (
            <li key={step.title} className="flex gap-5 px-6 py-6">
              <span className="pt-1 font-mono text-sm text-brand-300">{String(i + 1).padStart(2, '0')}</span>
              <div>
                <h2 className="text-lg font-bold">{step.title}</h2>
                <p className="mt-1.5 text-[15px] leading-relaxed text-slate-400">{step.body}</p>
              </div>
            </li>
          ))}
        </ol>
      </div>
    </section>
  )
}

function Listings() {
  const [params, setParams] = useSearchParams()
  const readFromUrl = readFilters(params)
  // Prices are shown in the viewer's currency unless the URL names one.
  const displayCurrency = useDisplayCurrency()
  const filters = { ...readFromUrl, currency: readFromUrl.currency ?? displayCurrency ?? null }
  const sortId = useId()

  const invalidRange = filters.minPrice !== null && filters.maxPrice !== null && filters.minPrice > filters.maxPrice
  const listings = useListings(filters, { enabled: !invalidRange })
  const facets = useListingFacets()

  const update = (next: MarketplaceFilters) => {
    // Keep the scroll position; filtering is not a navigation.
    setParams(writeFilters(next), { preventScrollReset: true })
  }

  const pages = listings.data?.pages ?? []
  const items = pages.flatMap((p) => p.listings)
  const total = pages[0]?.total
  // Settled empty results only: not while loading, failing, or with a bad price range.
  const emptyKind = !invalidRange && listings.isSuccess ? listingsEmptyKind(filters, items.length) : 'results'
  const noSupply = emptyKind === 'no_supply'

  return (
    <section id="listings" aria-labelledby="listings-heading" className="mx-auto max-w-7xl scroll-mt-20 px-6 py-16 lg:px-10">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h2 id="listings-heading" className="font-display text-4xl">
            SaaS for sale
          </h2>
          <p className="mt-1.5 text-slate-500" aria-live="polite">
            {noSupply
              ? 'New listings appear here as sellers publish them.'
              : total === undefined ? ' ' : `${total} ${total === 1 ? 'listing' : 'listings'}`}
            {filters.q && total !== undefined && (
              <>
                {' '}
                for “<span className="text-ink">{filters.q}</span>”
              </>
            )}
          </p>
        </div>
        {!noSupply && <div className="flex flex-wrap items-center gap-3">
          <SaveSearchButton filters={filters} />
          <label htmlFor={sortId} className="text-sm text-slate-500">
            Sort by
          </label>
          <select
            id={sortId}
            value={filters.sort}
            onChange={(e) => {
              const sort = listingSortSchema.safeParse(e.target.value)
              if (sort.success) update({ ...filters, sort: sort.data })
            }}
            className="rounded-lg border border-slate-300 bg-white py-2.5 pr-8 pl-4 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
          >
            {listingSorts.map((s) => (
              <option key={s} value={s}>
                {sortLabel(s)}
              </option>
            ))}
          </select>
        </div>}
      </div>

      {noSupply ? <NoSupply /> : <div className="mt-8 grid gap-10 lg:grid-cols-[17rem_1fr]">
        <aside aria-label="Filters">
          {/* Collapsible on small screens, always open on desktop. */}
          <details className="group rounded-xl border border-slate-200 p-4 lg:hidden">
            <summary className="cursor-pointer font-semibold select-none">Filters</summary>
            <div className="mt-5">
              <FilterSidebar filters={filters} onChange={update} displayCurrency={displayCurrency} techStacks={facets.data?.techStacks.map((t) => t.name) ?? []} />
            </div>
          </details>
          <div className="hidden lg:block">
            <FilterSidebar filters={filters} onChange={update} displayCurrency={displayCurrency} techStacks={facets.data?.techStacks.map((t) => t.name) ?? []} />
          </div>
        </aside>

        <div className="min-w-0">
          <div className="flex flex-wrap gap-2" role="group" aria-label="Stage">
            {stageTabs.map((tab) => {
              const active = filters.stage === tab.value
              return (
                <button
                  key={tab.label}
                  type="button"
                  aria-pressed={active}
                  onClick={() => update({ ...filters, stage: tab.value })}
                  className={`rounded-lg border px-4 py-2.5 text-[15px] font-medium transition ${
                    active ? 'border-ink bg-ink text-white' : 'border-slate-300 bg-white text-ink hover:border-slate-400'
                  }`}
                >
                  {tab.label}
                </button>
              )
            })}
          </div>

          <div className="mt-5">
            {invalidRange ? (
              <p className="rounded-xl border border-dashed border-slate-300 p-10 text-center text-slate-600">
                Fix the price range to see results.
              </p>
            ) : listings.isPending ? (
              <div className="grid gap-5 md:grid-cols-2" aria-busy="true" aria-label="Loading listings">
                {Array.from({ length: 4 }, (_, i) => (
                  <ListingCardSkeleton key={i} />
                ))}
              </div>
            ) : listings.isError && items.length === 0 ? (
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
              <EmptyState
                title="No listings match these filters."
                extra={
                  <>
                    <SaveSearchButton filters={filters} label="Save this search" className={primaryButton} />
                    <button
                      type="button"
                      onClick={() => update({ ...emptyFilters, sort: filters.sort })}
                      className={secondaryButton}
                    >
                      Clear all filters
                    </button>
                  </>
                }
              >
                <p>Save this search and we'll email you when a software or SaaS business that matches is listed, or widen the filters.</p>
              </EmptyState>
            ) : (
              <>
                <ul className={`grid gap-5 transition-opacity duration-200 md:grid-cols-2 ${listings.isPlaceholderData ? 'opacity-60' : ''}`}>
                  {items.map((listing, i) => (
                    // Each page of results cascades in; cards already on screen don't re-animate.
                    <li key={listing.id} className="flex animate-enter" style={{ animationDelay: `${Math.min(i % LISTINGS_PAGE_SIZE, 6) * 40}ms` }}>
                      <ListingCard listing={listing} />
                    </li>
                  ))}
                </ul>
                {listings.isFetchNextPageError && <p role="alert" className="mt-6 text-center text-red-700">{listings.error.message}</p>}
                {listings.hasNextPage && (
                  <div className="mt-8 text-center">
                    <button
                      type="button"
                      disabled={listings.isFetchingNextPage}
                      onClick={() => void listings.fetchNextPage()}
                      className="rounded-lg border border-slate-300 bg-white px-5 py-2.5 font-semibold hover:border-slate-400 disabled:opacity-60"
                    >
                      {listings.isFetchingNextPage ? 'Loading…' : 'Load more'}
                    </button>
                  </div>
                )}
              </>
            )}
          </div>
        </div>
      </div>}
    </section>
  )
}

const primaryButton = 'press rounded-lg bg-ink px-4 py-2.5 text-[15px] font-semibold text-white hover:bg-ink-soft'
const secondaryButton = 'rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-[15px] font-semibold text-ink hover:border-slate-400'

/**
 * Nothing is listed at all and no filter is set. Instead of "0 listings" and
 * an empty grid: one panel for buyers, one for sellers.
 */
function NoSupply() {
  const updates = useBuyerUpdatesAction('empty_marketplace')
  const sell = useSellAction()
  return (
    <div className="mt-8 grid gap-5 md:grid-cols-2">
      <EmptyState
        title="Hear about new listings first"
        actions={[updates]}
        extra={<SaveSearchButton filters={emptyFilters} label="Get listing alerts" className={secondaryButton} />}
      >
        <p>
          Nothing is for sale right now. Turn on listing alerts and we'll email you when a software or SaaS business is listed, or
          subscribe to the weekly digest.
        </p>
      </EmptyState>
      <EmptyState title="Selling a software product?" actions={[sell, valuationAction]}>
        <p>
          List it now and it's among the first businesses buyers see here. Not sure what to ask? The valuation calculator gives you a
          price range from your revenue and growth.
        </p>
      </EmptyState>
    </div>
  )
}

type Feature = { icon: ComponentType<SVGProps<SVGSVGElement>>; title: string; body: string; id?: string }

function Features() {
  const settings = usePublicSettings()
  const fee = settings.data ? formatBps(settings.data.successFeeBps, 'en-US') : null

  const features: Feature[] = [
    {
      icon: LockIcon,
      title: 'Escrow on every deal',
      body: 'Buyer funds are held until every asset on the transfer checklist is confirmed received.',
    },
    {
      icon: ShieldCheckIcon,
      title: 'Verified, not self-reported',
      body: 'Revenue comes straight from Stripe, Paddle, Lemon Squeezy or Dodo Payments; traffic from your analytics; code from a read-only repo scan.',
    },
    {
      icon: TransferIcon,
      title: 'Guided handover',
      body: 'Repo, infrastructure, Stripe subscriptions, domain and customer data move one checked step at a time.',
    },
    {
      id: 'pricing',
      icon: DocumentIcon,
      title: 'Success fee only',
      body: fee
        ? `Free to build and list. ${fee} of the final sale price when a deal closes.`
        : 'Free to build and list. A percentage of the final sale price when a deal closes.',
    },
  ]

  return (
    <section aria-label="Why Product Exit" className="border-t border-slate-200 bg-slate-50">
      <div className="mx-auto grid max-w-7xl gap-10 px-6 py-16 sm:grid-cols-2 lg:grid-cols-4 lg:px-10">
        {features.map(({ icon: FeatureIcon, title, body, id }) => (
          <div key={title} id={id} className="scroll-mt-24">
            <FeatureIcon className="size-7 text-brand-600" />
            <h2 className="mt-4 text-xl font-bold tracking-tight">{title}</h2>
            <p className="mt-2 leading-relaxed text-slate-600">{body}</p>
          </div>
        ))}
      </div>
    </section>
  )
}

/** The public marketplace. Browsing needs no account. */
export function MarketplacePage() {
  const settings = usePublicSettings()
  if (settings.data?.waitlistMode) return <WaitlistPanel />
  return (
    <>
      <Hero />
      <BuyerOnboarding className="mx-auto max-w-7xl px-6 pt-10 lg:px-10" />
      <FeaturedStrip className="mx-auto max-w-7xl px-6 pt-16 lg:px-10" />
      <Listings />
      <Features />
    </>
  )
}
