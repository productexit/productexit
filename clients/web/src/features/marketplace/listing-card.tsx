import { FeaturedLabel, PlanBadge } from '../promotions/badges'
import { UnverifiedDomainBadge } from '../studio/domain-badge'
import { WatchButton } from '../watch/watch-button'
import { Link } from 'react-router'
import { ArrowRightIcon, LockIcon } from '../../components/icons'
import { ProductLogo } from '../../components/product-logo'
import { timeLeft, utcMonth } from '../../lib/format'
import { approxMoney, showsConversion } from '../../lib/currency'
import { formatMoney } from '../../lib/money'
import { useNow } from '../../lib/use-now'
import { assetTypeLabel, categoryLabel, stageLabel } from './labels'
import type { ListingChannel, ListingSummary, Stage } from './schemas'

const MAX_STACK_TAGS = 3

const count = new Intl.NumberFormat('en-US')

function formatAge(months: number): string {
  return months < 1 ? '<1 mo' : `${months} mo`
}

type Metric = { label: string; value: string }

/** A channel's audience and revenue. What the NDA hides is left out. */
function channelMetrics(channel: ListingChannel, currency: string): Metric[] {
  const metrics: Metric[] = []
  if (channel.subscribers !== null) metrics.push({ label: 'Subscribers', value: count.format(channel.subscribers) })
  if (channel.monthlyViews !== null) metrics.push({ label: 'Monthly views', value: count.format(channel.monthlyViews) })
  if (channel.monthlyRevenueCents !== null) {
    metrics.push({ label: 'Monthly revenue', value: formatMoney(channel.monthlyRevenueCents, currency, 'en-US', { trimZeroFraction: true }) })
  }
  return metrics
}

/** Post-revenue cards show revenue; pre-revenue cards show traction signals. */
function cardMetrics(listing: ListingSummary): Metric[] {
  if (listing.channel) return channelMetrics(listing.channel, listing.currency)
  const age = { label: 'Age', value: formatAge(listing.ageMonths) }
  switch (listing.stage) {
    case 'post_revenue':
      return [
        {
          label: 'MRR',
          value:
            listing.mrrCents === null
              ? '—'
              : formatMoney(listing.mrrCents, listing.currency, 'en-US', { trimZeroFraction: true }),
        },
        { label: 'Customers', value: listing.payingCustomers === null ? '—' : count.format(listing.payingCustomers) },
        age,
      ]
    case 'pre_revenue':
      return [...listing.traction.slice(0, 2).map((t) => ({ label: t.label, value: count.format(t.value) })), age]
    default: {
      const exhaustive: never = listing.stage
      return exhaustive
    }
  }
}

function stageBadgeClass(stage: Stage): string {
  switch (stage) {
    case 'post_revenue':
      return 'bg-brand-50 text-brand-700'
    case 'pre_revenue':
      return 'bg-orange-50 text-orange-700'
    default: {
      const exhaustive: never = stage
      return exhaustive
    }
  }
}

function PriceBlock({ listing }: { listing: ListingSummary }) {
  const now = useNow(30_000)
  const price = (cents: number) => formatMoney(cents, listing.currency, 'en-US', { trimZeroFraction: true })
  const a = listing.auction
  if (!a) {
    return (
      <div>
        <p className="text-xs text-slate-500">Asking price</p>
        <p className="text-[26px] leading-tight font-extrabold tracking-tight">{price(listing.askingPriceCents)}</p>
        {showsConversion(listing) && <p className="text-xs text-slate-500">{approxMoney(listing.displayPriceCents, listing.displayCurrency)}</p>}
      </div>
    )
  }
  return (
    <div>
      <p className="text-xs text-slate-500">{a.currentBidCents === null ? 'Starting bid' : 'Current bid'}</p>
      <p className="text-[26px] leading-tight font-extrabold tracking-tight">{price(a.currentBidCents ?? a.startingBidCents)}</p>
      {showsConversion(listing) && <p className="text-xs text-slate-500">{approxMoney(listing.displayPriceCents, listing.displayCurrency)}</p>}
      <p className="mt-1 text-xs text-slate-600">
        {a.bidCount} {a.bidCount === 1 ? 'bid' : 'bids'}
        {a.endsAt && <> · {timeLeft(a.endsAt, now) === 'Ended' ? 'Ended' : `${timeLeft(a.endsAt, now)} left`}</>}
        {a.reserveMet && <> · <span className="font-semibold text-brand-700">Reserve met</span></>}
      </p>
    </div>
  )
}

export function ListingCard({ listing }: { listing: ListingSummary }) {
  const metrics = cardMetrics(listing)

  return (
    <article className="group relative flex w-full flex-col rounded-2xl border border-slate-200 bg-white p-6 transition duration-200 hover:-translate-y-0.5 hover:border-brand-300 hover:shadow-[0_6px_24px_-12px_rgba(91,47,224,0.35)] focus-within:ring-2 focus-within:ring-brand-600">
      <div className="flex items-center justify-between gap-3">
        <p className="flex flex-wrap items-center gap-2 font-mono text-xs text-slate-500">
          {listing.featured && <FeaturedLabel />}
          {categoryLabel(listing.category)}
          {/* Most listings are web apps, so only the others say what they are. */}
          {listing.assetType !== 'web_app' && (
            <span className="rounded bg-slate-100 px-1.5 py-0.5 font-sans text-[11px] font-semibold text-slate-700">{assetTypeLabel(listing.assetType)}</span>
          )}
          <PlanBadge plan={listing.plan} />
          {listing.domainUnverified && <UnverifiedDomainBadge />}
          {listing.auction && <span className="rounded bg-ink px-1.5 py-0.5 font-sans text-[11px] font-semibold text-white">Auction</span>}
          {listing.earlyAccess && (
            <span className="rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-semibold text-amber-800">Early access</span>
          )}
          {listing.ndaRequired && (
            <span title="Some details show after you sign an NDA" className="flex items-center gap-1 rounded bg-orange-50 px-1.5 py-0.5 font-sans text-[11px] font-semibold text-orange-800">
              <LockIcon className="size-3" aria-hidden="true" /> NDA
            </span>
          )}
        </p>
        <span className="flex shrink-0 items-center gap-1">
          <span className={`rounded-full whitespace-nowrap px-2.5 py-0.5 text-xs font-semibold ${stageBadgeClass(listing.stage)}`}>
            {stageLabel(listing.stage)}
          </span>
          <WatchButton listingId={listing.id} name={listing.name} className="-mr-1.5" />
        </span>
      </div>

      <div className="mt-4 flex items-center gap-3">
        <ProductLogo name={listing.name} logoUrl={listing.logoUrl} size="sm" />
        <h3 className="min-w-0 text-2xl font-bold tracking-tight">
          {/* Stretched link: the whole card is clickable, with a single tab stop. */}
          <Link to={listing.path} className="outline-none after:absolute after:inset-0 after:rounded-2xl">
            {listing.name}
          </Link>
        </h3>
      </div>
      <p className="mt-1.5 text-slate-600">{listing.tagline}</p>

      {metrics.length > 0 && (
        <dl className="mt-5 grid grid-cols-3 gap-3 rounded-xl bg-slate-50 px-4 py-3.5">
          {metrics.map((m) => (
            <div key={m.label} className="min-w-0">
              <dt className="truncate text-xs text-slate-500">{m.label}</dt>
              <dd className="mt-1 truncate font-mono text-[15px] font-medium text-ink">{m.value}</dd>
            </div>
          ))}
        </dl>
      )}
      {listing.channel?.revenueReviewedAt && (
        <p className="mt-2 text-xs text-slate-600">Revenue reviewed by staff {utcMonth(listing.channel.revenueReviewedAt)}</p>
      )}

      {listing.techStack.length > 0 && (
        <ul className="mt-4 flex flex-wrap gap-1.5" aria-label="Tech stack">
          {listing.techStack.slice(0, MAX_STACK_TAGS).map((tech) => (
            <li key={tech} className="rounded-md border border-slate-200 px-2 py-0.5 font-mono text-xs text-slate-600">
              {tech}
            </li>
          ))}
        </ul>
      )}

      {/* Pushes the price row to the bottom so cards in a row line up. */}
      <div className="min-h-5 flex-1" />
      <div className="flex items-end justify-between gap-4 border-t border-slate-200 pt-4">
        <PriceBlock listing={listing} />
        <span aria-hidden="true" className="flex items-center gap-1 pb-1 text-sm font-semibold text-brand-600">
          View listing <ArrowRightIcon className="size-3.5 transition-transform duration-200 group-hover:translate-x-0.5" />
        </span>
      </div>
    </article>
  )
}

export function ListingCardSkeleton() {
  return (
    <div className="skeleton rounded-2xl border border-slate-200 bg-white p-6" aria-hidden="true">
      <div className="h-3 w-24 rounded bg-slate-200" />
      <div className="mt-5 h-6 w-40 rounded bg-slate-200" />
      <div className="mt-3 h-4 w-full rounded bg-slate-100" />
      <div className="mt-5 h-16 rounded-xl bg-slate-100" />
      <div className="mt-6 h-8 w-32 rounded bg-slate-200" />
    </div>
  )
}
