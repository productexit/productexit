import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'
import { CheckIcon, ShieldCheckIcon } from '../components/icons'
import { ProductLogo } from '../components/product-logo'
import { IdentityBadge, VerifiedBadge } from '../components/verified-badge'
import { ApiError, isGone } from '../lib/api'
import { CodeCard } from '../features/github/code-card'
import { amountHint, currencySymbol, formatCount, initials, longDate, money, moneyTextToCents, percentFromBps, symbolPadding, timeAgo } from '../lib/format'
import { useAuth } from '../features/auth/auth-context'
import { AskSeller } from '../features/messages/ask-seller'
import { RatingSummary } from '../features/reviews/rating'
import { useListing, useMakeOffer } from '../features/listing/api'
import { useDisplayCurrency } from '../features/currency/use-display-currency'
import { approxMoney, showsConversion } from '../lib/currency'
import { BuyerAcknowledgement, ListingDisclaimer } from '../features/legal/acknowledge'
import { BuyerOfferActions } from '../features/offers/buyer-actions'
import { ReportListing } from '../features/listing/report-listing'
import { WatchButton } from '../features/watch/watch-button'
import { annualRevenueCents } from '../features/listing/annual-revenue'
import { ChannelSection } from '../features/listing/channel-section'
import { AuctionPanel, BidHistory } from '../features/listing/auction-panel'
import { ListingLinks } from '../features/links/listing-links'
import { ListingGallery } from '../features/media/gallery'
import { MrrChart } from '../features/listing/mrr-chart'
import { MrrCaveats } from '../features/listing/mrr-caveats'
import { MetricsPanel } from '../features/listing/metrics-panel'
import { VerifiedTrafficCard } from '../features/listing/traffic-card'
import { EarlyAccessNotice, MetricsExport } from '../features/membership/listing-perks'
import { NdaPanel } from '../features/nda/nda-panel'
import { ListingDataRoom } from '../features/dataroom/room'
import type { ListingDetail, RevenueSource, Verification } from '../features/listing/schemas'
import { assetTypeLabel, billingModelLabel, categoryLabel, stageLabel } from '../features/marketplace/labels'
import { BuyerRequirementsNotice, FirstOfferNudge, RequirementFailure } from '../features/buyers/requirements'
import { PlanBadge } from '../features/promotions/badges'
import { UnverifiedDomainBadge } from '../features/studio/domain-badge'
import { returnTo } from '../features/auth/return-to'
import { DigestPanel } from '../features/newsletter/digest-form'

// Categorical order for the language bar, validated with the dataviz script.
// More than three languages fold into "Other" (the fourth slot).
const languageColors = ['#5b2fe0', '#ea580c', '#0891b2', '#ca8a04'] as const

function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-2xl border border-slate-200 bg-white p-7 ${className}`}>{children}</section>
}

const previewSentences = 6

// Cuts text after the first `limit` sentences; returns null when it already fits.
function truncateSentences(text: string, limit: number): string | null {
  const re = /[.!?]+(?=\s|$)/g
  let count = 0
  let match: RegExpExecArray | null
  while ((match = re.exec(text)) !== null) {
    count++
    if (count === limit) {
      const end = match.index + match[0].length
      return text.slice(end).trim() ? text.slice(0, end) : null
    }
  }
  return null
}

function ExpandableText({ text }: { text: string }) {
  const [expanded, setExpanded] = useState(false)
  const id = useId()
  const preview = truncateSentences(text, previewSentences)
  const collapsed = preview !== null && !expanded
  const minutes = Math.max(1, Math.round(text.split(/\s+/).length / 200))
  return (
    <div className="mt-4">
      <p
        id={id}
        className="text-lg leading-relaxed whitespace-pre-line text-slate-700"
        style={
          collapsed ? { maskImage: 'linear-gradient(to bottom, black 35%, transparent)', WebkitMaskImage: 'linear-gradient(to bottom, black 35%, transparent)' } : undefined
        }
      >
        {collapsed ? preview : text}
      </p>
      {preview !== null && (
        <div className="mt-2 text-center">
          <button
            type="button"
            aria-expanded={expanded}
            aria-controls={id}
            onClick={() => setExpanded(!expanded)}
            className="text-base font-medium text-brand-700 hover:underline"
          >
            {expanded ? 'Show less' : `Read all (${minutes} min)`}
          </button>
        </div>
      )}
    </div>
  )
}

function revenueSourceLabel(source: RevenueSource): string | null {
  switch (source) {
    case 'stripe':
      return 'Stripe'
    case 'paddle':
      return 'Paddle'
    case 'lemon_squeezy':
      return 'Lemon Squeezy'
    case 'dodo_payments':
      return 'Dodo Payments'
    case 'self_reported':
    case '':
      return null
    default: {
      const exhaustive: never = source
      return exhaustive
    }
  }
}

function verificationTitle(kind: Verification['kind']): string {
  switch (kind) {
    case 'revenue':
      return 'Revenue verified'
    case 'code_scan':
      return 'Code scan passed'
    case 'domain':
      return 'Domain ownership confirmed'
    case 'traffic':
      return 'Traffic verified'
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

function MetricsGrid({ listing }: { listing: ListingDetail }) {
  const m = listing.metrics
  const c = listing.currency
  // Figures the seller typed in, rather than ones Product Exit has verified, say so.
  const unverified = !listing.verifications.some((v) => v.kind === 'revenue' && v.status === 'passed')
  const metrics: { label: string; value: string; selfReported?: boolean }[] = []
  if (listing.stage === 'post_revenue') {
    if (m.mrrCents !== null) metrics.push({ label: 'Monthly recurring revenue', value: money(m.mrrCents, c), selfReported: unverified })
    if (m.trailingRevenueCents !== null)
      metrics.push({ label: 'Trailing 12-mo revenue', value: money(m.trailingRevenueCents, c), selfReported: unverified })
    if (m.payingCustomers !== null) metrics.push({ label: 'Paying customers', value: formatCount(m.payingCustomers), selfReported: unverified })
    if (m.churnBps !== null) metrics.push({ label: 'Monthly churn', value: percentFromBps(m.churnBps), selfReported: unverified })
  } else {
    for (const t of listing.traction) metrics.push({ label: t.label, value: formatCount(t.value), selfReported: true })
  }
  if (m.monthlyCostsCents !== null) metrics.push({ label: 'Monthly costs', value: money(m.monthlyCostsCents, c), selfReported: true })
  if (m.nrrBps !== null) metrics.push({ label: 'Net revenue retention', value: percentFromBps(m.nrrBps), selfReported: unverified })
  metrics.push({ label: 'Age', value: `${listing.ageMonths} mo` })

  const verifiedBy = revenueSourceLabel(m.revenueSource)
  const verifiedBadge =
    verifiedBy && !unverified && listing.stage === 'post_revenue' ? (
      <p className="mb-2 flex items-center gap-1.5 text-sm font-medium text-brand-700">
        <ShieldCheckIcon className="size-4" /> Verified by {verifiedBy}
        {m.revenueSyncedAt ? ` · last synced ${timeAgo(m.revenueSyncedAt)}` : ''}
      </p>
    ) : verifiedBy && m.revenueVerifiedUntil && listing.stage === 'post_revenue' ? (
      <p className="mb-2 text-sm font-medium text-slate-600">
        Verified by {verifiedBy} until {longDate(m.revenueVerifiedUntil)}
      </p>
    ) : null

  return (
    <div>
      {verifiedBadge}
      <dl className="grid grid-cols-2 overflow-hidden rounded-2xl border border-slate-200 bg-slate-200 sm:grid-cols-4" style={{ gap: 1 }}>
        {metrics.map((metric, i) => {
          // The last cell spans the rest of its row so the grid reads as one
          // block (filler cells inside a <dl> would break its dt/dd groups).
          const rest = i === metrics.length - 1 ? (4 - (metrics.length % 4)) % 4 : 0
          return (
            <div key={metric.label} className={`bg-white px-6 py-5 ${spanClass[rest]}`}>
              <dt className="text-sm text-slate-500">{metric.label}</dt>
              <dd className="mt-1.5">
                <span className="block font-mono text-[28px] leading-tight font-medium">{metric.value}</span>
                {metric.selfReported && <span className="mt-1 block text-xs font-medium text-amber-700">Self-reported</span>}
              </dd>
            </div>
          )
        })}
      </dl>
    </div>
  )
}

const spanClass = ['', 'sm:col-span-2', 'sm:col-span-3', 'sm:col-span-4'] as const

function LanguageBar({ languages }: { languages: ListingDetail['tech']['languages'] }) {
  const top = languages.slice(0, 3)
  const otherBps = languages.slice(3).reduce((sum, l) => sum + l.shareBps, 0)
  const segments = otherBps > 0 ? [...top, { name: 'Other', shareBps: otherBps }] : top
  return (
    <div className="mt-5">
      <div className="flex h-2.5 gap-[2px] overflow-hidden rounded-full" aria-hidden="true">
        {segments.map((l, i) => (
          <div key={l.name} style={{ flexGrow: l.shareBps, backgroundColor: languageColors[i] }} />
        ))}
      </div>
      <ul className="mt-3 flex flex-wrap gap-x-5 gap-y-1 text-sm text-slate-600" aria-label="Languages">
        {segments.map((l, i) => (
          <li key={l.name} className="flex items-center gap-2">
            <span className="size-2.5 rounded-sm" style={{ backgroundColor: languageColors[i] }} aria-hidden="true" />
            {l.name} {percentFromBps(l.shareBps, 1)}
          </li>
        ))}
      </ul>
    </div>
  )
}

function OfferPanel({ listing }: { listing: ListingDetail }) {
  const auth = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [mode, setMode] = useState<'offer' | 'buy' | null>(null)
  const makeOffer = useMakeOffer(listing.id)
  const amountId = useId()
  const messageId = useId()
  const viewer = listing.viewer
  const asking = money(listing.askingPriceCents, listing.currency)
  // The buttons and the form replace each other, so focus would fall to the
  // page. Move it into the form on open and back to the button on close.
  const [amountError, setAmountError] = useState('')
  const formRef = useRef<HTMLFormElement>(null)
  const offerButtonRef = useRef<HTMLButtonElement>(null)
  const wasOpen = useRef(false)
  // After sending, the form gives way to the offer summary. Focus moves there
  // so keyboard and screen reader users land on the result, not the page top.
  const justSent = useRef(false)
  const focusSent = (el: HTMLDivElement | null) => {
    if (el && justSent.current) {
      justSent.current = false
      el.focus()
    }
  }
  useEffect(() => {
    if (mode) formRef.current?.querySelector<HTMLElement>('input, textarea, button')?.focus()
    else if (wasOpen.current) offerButtonRef.current?.focus()
    wasOpen.current = mode !== null
  }, [mode])

  function open(next: 'offer' | 'buy') {
    if (auth.status !== 'authenticated') {
      navigate('/login', { state: { from: returnTo(location) } })
      return
    }
    makeOffer.reset()
    setAmountError('')
    setMode(next)
  }

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const amountCents = mode === 'buy' ? listing.askingPriceCents : moneyTextToCents(String(form.get('amount') ?? ''))
    setAmountError(amountCents === null ? amountHint : amountCents < 100 ? 'Offer at least 1.' : '')
    if (amountCents === null || amountCents < 100) return
    // Only a share sale is named in the request: an asset sale is the default.
    const saleType = listing.saleTypesAccepted.length === 1 ? listing.saleTypesAccepted[0] : String(form.get('saleType') ?? 'asset')
    makeOffer.mutate(
      {
        amountCents,
        message: String(form.get('message') ?? ''),
        currency: listing.currency,
        ...(saleType === 'share' ? { saleType: 'share' as const } : {}),
      },
      {
        onSuccess: () => {
          justSent.current = true
          setMode(null)
        },
      },
    )
  }

  if (viewer?.dealId) {
    return (
      <Link to={`/deals/${viewer.dealId}`} className="press mt-6 block rounded-xl bg-brand-600 py-3.5 text-center font-semibold text-white hover:bg-brand-700">
        Open your deal room
      </Link>
    )
  }
  if (viewer?.isSeller) {
    return (
      <p className="mt-6 rounded-xl bg-slate-50 p-4 text-[15px] text-slate-700">
        This is your listing. Review offers in your <Link to="/studio" className="font-semibold text-brand-600">Studio</Link>.
      </p>
    )
  }
  if (listing.status === 'under_offer') {
    return (
      <p className="mt-6 rounded-xl bg-orange-50 p-4 text-[15px] text-orange-800">
        {listing.underLoi ? 'Under LOI. The seller is in exclusive talks.' : 'Under offer. A deal is in progress.'}
      </p>
    )
  }
  if (viewer?.pendingOffer) {
    const offer = viewer.pendingOffer
    return (
      <div ref={focusSent} tabIndex={-1} className="mt-6 animate-enter rounded-xl bg-slate-50 p-4 focus:outline-none">
        {offer.awaiting === 'seller' && (
          <p className="text-[15px] text-slate-800">
            Your offer of <span className="font-semibold">{money(offer.amountCents, listing.currency)}</span> is with the
            seller.
          </p>
        )}
        <BuyerOfferActions offer={offer} currency={listing.currency} listingName={listing.name} assetType={listing.assetType} />
      </div>
    )
  }

  if (mode) {
    return (
      <form ref={formRef} onSubmit={submit} aria-label={mode === 'buy' ? 'Buy at asking price' : 'Make an offer'} className="mt-6 animate-enter space-y-4">
        {mode === 'offer' ? (
          <div>
            <label htmlFor={amountId} className="text-sm font-medium">Your offer</label>
            <div className="relative mt-1">
              <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-slate-400">{currencySymbol(listing.currency)}</span>
              <input
                id={amountId}
                name="amount"
                inputMode="decimal"
                required
                aria-invalid={amountError !== '' || undefined}
                aria-describedby={amountError ? `${amountId}-error` : undefined}
                autoComplete="off"
                defaultValue={(listing.askingPriceCents / 100).toLocaleString('en-US', { minimumFractionDigits: listing.askingPriceCents % 100 === 0 ? 0 : 2 })}
                className={`w-full rounded-lg border border-slate-300 py-2.5 pr-3 ${symbolPadding(listing.currency)} font-mono focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none`}
              />
            </div>
            {amountError && <p id={`${amountId}-error`} role="alert" className="mt-1 text-sm text-red-700">{amountError}</p>}
          </div>
        ) : (
          <p className="rounded-lg bg-slate-50 p-3 text-[15px]">
            Offer the full asking price of <span className="font-semibold">{asking}</span>. The seller confirms, then
            you both sign the agreements.
          </p>
        )}
        {listing.saleTypesAccepted.length > 1 && (
          <fieldset className="space-y-2 text-sm">
            <legend className="font-medium">How would you like to buy it?</legend>
            <label className="flex items-start gap-2">
              <input type="radio" name="saleType" value="asset" defaultChecked className="mt-1" />
              <span>Asset sale: the business's assets change hands.</span>
            </label>
            <label className="flex items-start gap-2">
              <input type="radio" name="saleType" value="share" className="mt-1" />
              <span>Share sale: the company itself changes hands. Starts with a letter of intent.</span>
            </label>
          </fieldset>
        )}
        <div>
          <label htmlFor={messageId} className="text-sm font-medium">Note to the seller (optional)</label>
          <textarea
            id={messageId}
            name="message"
            rows={3}
            maxLength={2000}
            className="mt-1 w-full rounded-lg border border-slate-300 p-3 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
          />
        </div>
        <BuyerAcknowledgement id={`${messageId}-ack`} />
        {auth.status === 'authenticated' && <FirstOfferNudge />}
        <RequirementFailure error={makeOffer.error} />
        <div className="flex gap-2">
          <button type="submit" disabled={makeOffer.isPending} className="flex-1 rounded-xl bg-brand-600 py-3 font-semibold text-white hover:bg-brand-700 disabled:opacity-60">
            {makeOffer.isPending ? 'Sending…' : mode === 'buy' ? `Offer ${asking}` : 'Send offer'}
          </button>
          <button type="button" onClick={() => setMode(null)} className="rounded-xl border border-slate-300 px-4 font-semibold hover:bg-slate-50">
            Cancel
          </button>
        </div>
      </form>
    )
  }

  return (
    <div className="mt-6 space-y-3">
      <button ref={offerButtonRef} type="button" onClick={() => open('offer')} className="w-full rounded-xl bg-brand-600 py-3.5 font-semibold text-white hover:bg-brand-700">
        Make an offer
      </button>
      <button type="button" onClick={() => open('buy')} className="w-full rounded-xl border-2 border-ink py-3 font-semibold hover:bg-slate-50">
        Buy at asking price
      </button>
    </div>
  )
}

function SellerName({ seller }: { seller: ListingDetail['seller'] }) {
  return (
    <>
      {seller.displayName}
      {seller.identityVerified && <IdentityBadge className="size-4" />}
      {seller.backgroundClear && <VerifiedBadge className="size-4" />}
    </>
  )
}

function ListingView({ listing }: { listing: ListingDetail }) {
  const m = listing.metrics
  const source = revenueSourceLabel(m.revenueSource)
  const annual = annualRevenueCents(listing)
  const channel = listing.channel
  // The company itself is for sale, not its assets.
  const sharesOnly = listing.assetType === 'company' && listing.saleTypesAccepted.length === 1 && listing.saleTypesAccepted[0] === 'share'
  const passed = listing.verifications.filter((v) => v.status === 'passed')
  const tech = listing.tech
  const techSummary = [
    tech.commitCount !== null && `${formatCount(tech.commitCount)} commits`,
    tech.testCoverageBps !== null && `${percentFromBps(tech.testCoverageBps)} test coverage`,
    tech.codeScanPassed && 'code scan passed',
  ].filter(Boolean)

  return (
    <div className="mx-auto max-w-7xl px-6 py-10 lg:px-10">
      <nav aria-label="Breadcrumb">
        <ol className="flex flex-wrap gap-2 text-[15px] text-slate-600">
          <li><Link to="/listings" className="hover:text-ink">Marketplace</Link> /</li>
          <li><Link to={`/?category=${listing.category}`} className="hover:text-ink">{categoryLabel(listing.category)}</Link> /</li>
          <li aria-current="page" className="text-ink">{listing.name}</li>
        </ol>
      </nav>

      <header className="mt-8 flex gap-6">
        <ProductLogo name={listing.name} logoUrl={listing.logoUrl} className="hidden sm:flex" />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-4">
            <h1 className="font-display text-5xl">{listing.name}</h1>
            <span className="rounded-full bg-slate-100 px-3 py-1 text-sm font-semibold text-slate-700">{assetTypeLabel(listing.assetType)}</span>
            <span className="rounded-full bg-brand-50 px-3 py-1 text-sm font-semibold text-brand-700">{stageLabel(listing.stage)}</span>
            {listing.auction && <span className="rounded-full bg-ink px-3 py-1 text-sm font-semibold text-white">Auction</span>}
            <PlanBadge plan={listing.plan} />
            {listing.domainUnverified && <UnverifiedDomainBadge />}
            {!listing.viewer?.isSeller && <WatchButton listingId={listing.id} name={listing.name} />}
          </div>
          <p className="mt-3 text-lg text-slate-600">
            {listing.tagline} {channel ? 'Listed' : `${billingModelLabel(listing.billingModel)} billing · listed`} {timeAgo(listing.publishedAt)}.
          </p>
        </div>
        {listing.viewer?.isSeller && listing.viewer.productId && (
          <Link
            to={`/studio/listings/${listing.viewer.productId}`}
            className="press h-fit shrink-0 rounded-lg bg-brand-600 px-5 py-2.5 text-sm font-semibold text-white hover:bg-brand-700"
          >
            Edit listing
          </Link>
        )}
      </header>

      <div className="mt-8 grid gap-6 lg:grid-cols-[1fr_24rem]">
        <div className="min-w-0 space-y-6">
          <EarlyAccessNotice listing={listing} />
          <NdaPanel listing={listing} />
          <ListingDataRoom listingId={listing.id} isSeller={listing.viewer?.isSeller ?? false} />
          <ListingGallery name={listing.name} video={listing.video} images={listing.images} />
          {channel ? (
            <ChannelSection channel={channel} currency={listing.currency} />
          ) : (
            <>
              <MetricsGrid listing={listing} />
              <MetricsPanel metrics={listing.saasMetrics} currency={listing.currency} />
            </>
          )}
          {!channel && listing.traffic && <VerifiedTrafficCard traffic={listing.traffic} />}
          <ListingDisclaimer />

          {listing.auction && (
            <Card>
              <h2 className="text-2xl font-bold tracking-tight">Bid history</h2>
              <BidHistory auction={listing.auction} currency={listing.currency} />
            </Card>
          )}

          {!channel && listing.stage === 'post_revenue' && listing.mrrHistory.length >= 2 && (
            <Card>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <h2 className="text-2xl font-bold tracking-tight">MRR, last {listing.mrrHistory.length} months</h2>
                {source && m.revenueVerifiedUntil ? (
                  <p className="text-sm font-medium text-slate-600">
                    Verified by {source} until {longDate(m.revenueVerifiedUntil)}
                  </p>
                ) : source && m.revenueSyncedAt ? (
                  <p className="flex items-center gap-1.5 text-sm font-medium text-brand-700">
                    <ShieldCheckIcon className="size-4" /> Verified by {source} · synced {timeAgo(m.revenueSyncedAt)}
                  </p>
                ) : (
                  <p className="text-sm text-slate-500">Self-reported</p>
                )}
              </div>
              <MrrChart points={listing.mrrHistory} currency={listing.currency} monthlyCostsCents={m.monthlyCostsCents} />
              <MrrCaveats caveats={listing.mrrCaveats} />
              <MetricsExport listing={listing} />
            </Card>
          )}

          {(listing.description || listing.saleReason) && (
            <Card>
              <h2 className="text-2xl font-bold tracking-tight">{channel ? 'About the channel' : 'About the product'}</h2>
              {listing.description && <ExpandableText text={listing.description} />}
              {listing.saleReason && (
                <>
                  <h3 className="mt-6 font-semibold">Why the seller is selling</h3>
                  <p className="mt-2 text-lg leading-relaxed whitespace-pre-line text-slate-700">{listing.saleReason}</p>
                </>
              )}
            </Card>
          )}

          {(listing.socials.length > 0 || listing.links.length > 0) && <ListingLinks socials={listing.socials} links={listing.links} />}

          {listing.inclusions.length > 0 && (
            <Card>
              <h2 className="text-2xl font-bold tracking-tight">What's included in the sale</h2>
              <ul className="mt-5 grid gap-x-8 gap-y-4 sm:grid-cols-2 xl:grid-cols-3">
                {listing.inclusions.map((item) => (
                  <li key={item} className="flex gap-3 text-[17px]">
                    <CheckIcon className="mt-1 size-4 shrink-0 text-brand-600" /> {item}
                  </li>
                ))}
              </ul>
            </Card>
          )}

          {!channel && (tech.languages.length > 0 || tech.services.length > 0) && (
            <Card>
              <div className="flex flex-wrap items-baseline justify-between gap-3">
                <h2 className="text-2xl font-bold tracking-tight">Tech &amp; infrastructure</h2>
                {techSummary.length > 0 && <p className="font-mono text-sm text-slate-600">{techSummary.join(' · ')}</p>}
              </div>
              {tech.languages.length > 0 && <LanguageBar languages={tech.languages} />}
              {tech.services.length > 0 && (
                <div className="mt-6 overflow-x-auto">
                  <table className="w-full text-left text-[15px]">
                    <thead className="text-sm text-slate-500">
                      <tr className="border-b border-slate-200">
                        <th scope="col" className="py-3 font-normal">Layer</th>
                        <th scope="col" className="py-3 font-normal">Service</th>
                        <th scope="col" className="py-3 font-normal">Transfers as</th>
                        <th scope="col" className="py-3 text-right font-normal">Monthly cost</th>
                      </tr>
                    </thead>
                    <tbody>
                      {tech.services.map((s) => (
                        <tr key={`${s.layer}-${s.service}`} className="border-b border-slate-200">
                          <td className="py-3.5 text-slate-600">{s.layer}</td>
                          <td className="py-3.5 font-medium">{s.service}</td>
                          <td className="py-3.5 text-slate-600">{s.transfersAs}</td>
                          <td className="py-3.5 text-right font-mono">
                            {s.monthlyCostCents !== null ? money(s.monthlyCostCents, listing.currency) : s.costNote || '—'}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </Card>
          )}

          {!channel && tech.code && <CodeCard code={tech.code} />}
        </div>

        <aside className="space-y-6" aria-label="Buy this product">
          <Card>
            {!listing.viewer?.isSeller && <BuyerRequirementsNotice requirements={listing.buyerRequirements} />}
            {sharesOnly && (
              <p className="mb-5 rounded-xl bg-brand-50 p-4 text-[15px] leading-relaxed text-brand-800">
                <span className="font-semibold">Sold as shares.</span> You buy the company itself, with everything it owns and owes. The sale starts
                with a letter of intent.
              </p>
            )}
            {listing.auction ? (
              <AuctionPanel listing={listing} auction={listing.auction} />
            ) : (
              <>
                <p className="text-sm text-slate-500">Asking price</p>
                <p className="font-display mt-1 text-5xl">{money(listing.askingPriceCents, listing.currency)}</p>
                {showsConversion(listing) && (
                  <p className="mt-1 font-mono text-sm text-slate-600">{approxMoney(listing.displayPriceCents, listing.displayCurrency)}</p>
                )}
                {annual !== null && (
                  <p className="mt-2 font-mono text-sm text-slate-600">
                    ≈ {(listing.askingPriceCents / annual).toFixed(1)}× annualized revenue
                  </p>
                )}
                <OfferPanel listing={listing} />
              </>
            )}
            {!listing.viewer?.isSeller && (
              <AskSeller listingId={listing.id} listingName={listing.name} sellerName={listing.seller.nameHidden ? 'the seller' : listing.seller.displayName} />
            )}
            <p className="mt-5 rounded-xl bg-slate-50 p-4 text-[15px] leading-relaxed text-slate-700">
              Your payment is held in escrow. It's released to the seller only after every handover item is confirmed
              and your {listing.inspectionDays}-day inspection window ends.
            </p>
            {(listing.supportDays !== null || listing.nonCompeteMonths !== null) && (
              <p className="mt-3 text-sm leading-relaxed text-slate-600">
                Handover contract: {[
                  listing.supportDays === null ? null : listing.supportDays === 0 ? 'no post-sale support' : `${listing.supportDays} days of support`,
                  listing.nonCompeteMonths === null ? null : listing.nonCompeteMonths === 0 ? 'no non-compete' : `a ${listing.nonCompeteMonths}-month non-compete`,
                ].filter(Boolean).join(' and ')}. You and the seller both sign it when an offer is accepted.
              </p>
            )}
          </Card>
          {!listing.viewer?.isSeller && <ReportListing listingId={listing.id} />}

          <Card>
            <h2 className="text-xl font-bold tracking-tight">Verification</h2>
            <ul className="mt-4 space-y-3.5">
              {passed.map((v) => (
                <li key={v.kind} className="flex gap-3">
                  <span className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-full bg-brand-50 text-brand-600">
                    <CheckIcon className="size-3.5" />
                  </span>
                  <div>
                    <p className="font-semibold">{verificationTitle(v.kind)}</p>
                    {v.detail && <p className="text-sm text-slate-500">{v.detail}</p>}
                  </div>
                </li>
              ))}
              {listing.seller.backgroundClear && (
                <li className="flex gap-3">
                  <span className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-full bg-emerald-500 text-white">
                    <CheckIcon className="size-3.5" />
                  </span>
                  <div>
                    <p className="font-semibold">Background check clear</p>
                    <p className="text-sm text-slate-500">Checked with Checkr</p>
                  </div>
                </li>
              )}
              {listing.seller.identityVerified && (
                <li className="flex gap-3">
                  <span className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-full bg-brand-50 text-brand-600">
                    <CheckIcon className="size-3.5" />
                  </span>
                  <div>
                    <p className="font-semibold">Seller identity verified</p>
                    <p className="text-sm text-slate-500">Government ID and selfie, checked with Stripe Identity</p>
                  </div>
                </li>
              )}
              {passed.length === 0 && !listing.seller.identityVerified && !listing.seller.backgroundClear && (
                <li className="text-[15px] text-slate-600">{channel?.revenueReviewedAt ? 'Nothing here is verified by a connected account. Staff reviewed the seller’s revenue exports only.' : 'No checks completed yet. Figures are self-reported.'}</li>
              )}
            </ul>
          </Card>

          <Card>
            <div className="flex items-center gap-4">
              {listing.seller.avatarUrl ? (
                <img src={listing.seller.avatarUrl} alt="" className="size-12 rounded-full object-cover" />
              ) : (
                <span className="flex size-12 items-center justify-center rounded-full bg-orange-50 font-semibold text-orange-700" aria-hidden="true">
                  {initials(listing.seller.displayName)}
                </span>
              )}
              <div>
                <p className="font-semibold">
                  {listing.seller.nameHidden ? (
                    <span className="inline-flex items-center gap-1.5"><SellerName seller={listing.seller} /></span>
                  ) : (
                    <Link to={`/u/${listing.seller.id}`} className="inline-flex items-center gap-1.5 hover:text-brand-800">
                      <SellerName seller={listing.seller} />
                    </Link>
                  )}
                </p>
                <p className="text-sm text-slate-500">
                  {[listing.seller.headline, `member since ${new Date(listing.seller.memberSince).getFullYear()}`]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
                <p className="text-sm">
                  {listing.seller.nameHidden ? (
                    <span className="text-slate-600">Name and reviews are shared once the seller approves your NDA.</span>
                  ) : (
                    <RatingSummary average={listing.seller.ratingAverage} count={listing.seller.ratingCount} />
                  )}
                </p>
              </div>
            </div>
            <dl className="mt-5 grid grid-cols-2 gap-4">
              <div>
                <dt className="text-sm text-slate-500">Products sold</dt>
                <dd className="font-mono">{listing.seller.productsSold}</dd>
              </div>
              {listing.supportDays !== null && (
                <div>
                  <dt className="text-sm text-slate-500">Post-sale support</dt>
                  <dd className="font-mono">{listing.supportDays} days</dd>
                </div>
              )}
              {listing.nonCompeteMonths !== null && (
                <div>
                  <dt className="text-sm text-slate-500">Non-compete</dt>
                  <dd className="font-mono">{listing.nonCompeteMonths === 0 ? 'None' : `${listing.nonCompeteMonths} months`}</dd>
                </div>
              )}
            </dl>
          </Card>
        </aside>
      </div>
    </div>
  )
}

export function ListingPage() {
  const { listingId = '' } = useParams()
  const [searchParams] = useSearchParams()
  const displayCurrency = useDisplayCurrency()
  const listing = useListing(listingId, searchParams.get('share') ?? '', displayCurrency ?? '')
  const navigate = useNavigate()
  const location = useLocation()
  const canonical = listing.data?.path
  // The old /listings/<id> form, and a stale slug, move to the canonical address.
  useEffect(() => {
    if (canonical && location.pathname !== canonical) void navigate({ pathname: canonical, search: location.search, hash: location.hash }, { replace: true })
  }, [canonical, location.pathname, location.search, location.hash, navigate])

  if (listing.isPending) {
    return <p className="mx-auto max-w-7xl px-6 py-16 text-slate-500 lg:px-10 animate-loading">Loading listing…</p>
  }
  // A failed refresh keeps the listing on screen, unless it is gone.
  if (listing.isLoadingError || isGone(listing.error)) {
    const notFound = listing.error instanceof ApiError && listing.error.status === 404
    return (
      <div className="mx-auto max-w-2xl px-6 py-24 text-center">
        <h1 className="font-display text-3xl">{notFound ? 'Listing not found' : "We couldn't load this listing"}</h1>
        <p className="mt-3 text-slate-600">
          {notFound ? 'It may have been sold or taken down.' : listing.error?.message}
        </p>
        <Link to="/listings" className="mt-6 inline-block font-semibold text-brand-600 hover:text-brand-800">
          ← Back to the marketplace
        </Link>
      </div>
    )
  }
  return (
    <div className="bg-slate-50">
      <ListingView listing={listing.data} />
      <div className="mx-auto max-w-7xl px-6 pb-16 empty:hidden lg:px-10">
        <DigestPanel source="listing" title="Not this one?">
          Get the week’s new listings by email every Monday. No account needed.
        </DigestPanel>
      </div>
    </div>
  )
}
