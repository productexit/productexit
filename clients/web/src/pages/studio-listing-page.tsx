import { GitHubCard } from '../features/github/github-card'
import { useCounterHighBid } from '../features/offers/api'
import { CounterDialog } from '../features/offers/counter-dialog'
import { useState, type ReactNode } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { ListingAnalyticsPanel } from '../features/analytics/panel'
import { DataRoomManage } from '../features/dataroom/manage'
import { CheckIcon } from '../components/icons'
import { money, timeLeft } from '../lib/format'
import { useNow } from '../lib/use-now'
import { WithdrawListing } from '../features/studio/withdraw-listing'
import { useConfirmPrice, useEndedAuctionActions, useStudioProduct, useWithdrawFromReview } from '../features/studio/api'
import { ChannelDetailsEditor } from '../features/studio/channel-editor'
import { ChannelRevenueReview } from '../features/studio/channel-review'
import { DeleteListingButton } from '../features/studio/delete-listing'
import { DomainVerify } from '../features/studio/domain-verify'
import { NoDomainControl } from '../features/studio/no-domain'
import { UnverifiedDomainBadge } from '../features/studio/domain-badge'
import { handoverContract } from '../features/deals/contract'
import { usePublicSettings, useStripeConnectOffered } from '../features/platform/api'
import { FeeSummary } from '../features/deals/fee-summary'
import { SignatureFields } from '../features/deals/signature-field'
import { useSigning } from '../features/deals/signing'
import { HandoverTermsEditor, ListingCopyEditor, RunbookEditor, ServicesEditor } from '../features/studio/editors'
import { channelReviewNote, columnLabel } from '../features/studio/labels'
import { ListingContentPanel } from '../features/studio/listing-editor'
import { OfferHistory } from '../features/offers/history'
import { OfferDecision } from '../features/studio/offer-decision'
import { BuyerRequirementsCard } from '../features/buyers/requirements-card'
import { LowerPriceCard } from '../features/studio/lower-price'
import { PriceCard } from '../features/studio/price-card'
import { ManagedSaleForm } from '../features/addons/managed-sale-form'
import { ValuationReportCard } from '../features/addons/valuation-card'
import { ReviewerActivityCard } from '../features/addons/reviewer-activity-card'
import { SaleTypesCard } from '../features/deal-structure/sale-types'
import { EarlyAccessCard } from '../features/membership/early-access-card'
import { FeatureCard } from '../features/promotions/feature-card'
import { ListingBoostCard } from '../features/boosts/boost-card'
import { MatchesCard } from '../features/matching/matches-card'
import { PlanStep } from '../features/promotions/plan-step'
import { SocialPostsCard } from '../features/promotions/social-opt-out'
import { ConnectStripeButton, RevenueSourceRows } from '../features/studio/revenue-source'
import { RevenueHandoverCard } from '../features/studio/revenue-handover'
import type { ReadinessKey, SourceKind, StudioProduct } from '../features/studio/schemas'

function readinessTitle(key: ReadinessKey, stage: StudioProduct['stage']): string {
  switch (key) {
    case 'connect_repo':
      return 'Connect source repository'
    case 'code_scan':
      return 'Run code scan'
    case 'verify_revenue':
      return stage === 'pre_revenue' ? 'Show traction' : 'Verify revenue (optional)'
    case 'connect_revenue_source':
      return 'Connect a revenue source (recommended)'
    case 'verify_domain':
      return 'Verify domain ownership'
    case 'runbook':
      return 'Add README and runbook'
    case 'accounts':
      return 'Inventory third-party accounts'
    case 'listing_copy':
      return 'Write the listing'
    case 'asking_price':
      return 'Confirm price and format'
    case 'handover_terms':
      return 'Sign handover terms'
    case 'channel_details':
      return 'Add the channel’s details'
    case 'channel_revenue_review':
      return 'Get your revenue reviewed'
    default: {
      const exhaustive: never = key
      return exhaustive
    }
  }
}

function Panel({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-2xl border border-slate-200 bg-white p-7 ${className}`}>{children}</section>
}

const actionButtonClass =
  'press inline-flex h-9 shrink-0 items-center justify-center rounded-lg border border-slate-300 bg-white px-3 text-sm font-semibold text-brand-700 hover:border-brand-300 hover:bg-brand-50 disabled:border-slate-200 disabled:bg-slate-50 disabled:text-slate-400 disabled:hover:border-slate-200 disabled:hover:bg-slate-50'

function checklistItems(product: StudioProduct) {
  return product.readiness.filter((item) => {
    if (item.key === 'connect_repo' || item.key === 'code_scan' || item.key === 'runbook') return false
    if (item.key === 'verify_revenue' && product.stage === 'pre_revenue') return false
    return true
  })
}

type EditorKey = 'verify_revenue' | 'connect_revenue_source' | 'runbook' | 'accounts' | 'listing_copy' | 'handover_terms' | 'domain' | 'channel_details' | 'channel_revenue_review'

function ReadinessChecklist({ product }: { product: StudioProduct }) {
  const [editing, setEditing] = useState<EditorKey | null>(null)
  const [keepDomainResult, setKeepDomainResult] = useState(false)
  const [domainRevision, setDomainRevision] = useState(0)
  const confirm = useConfirmPrice(product.id)
  const stripeOAuth = useStripeConnectOffered()
  const items = checklistItems(product)
  const reviewNote = channelReviewNote(product.channelReview)
  // Recommended steps show on the list but never count towards publishing.
  const required = items.filter((r) => !r.optional)
  const done = required.filter((r) => r.done).length
  const left = required.length - done
  const source = (kind: SourceKind) => product.sources.find((s) => s.kind === kind)
  // Names each step's button by its step ("Start" alone is ambiguous to a screen reader).
  const stepTitleId = (key: ReadinessKey) => `readiness-${product.id}-${key}`
  const stepButtonId = (key: ReadinessKey) => `readiness-button-${product.id}-${key}`

  function action(key: ReadinessKey, isDone: boolean): ReactNode {
    const edit = (k: EditorKey, start: string) => (
      <button type="button" id={stepButtonId(key)} className={actionButtonClass} aria-expanded={editing === k} aria-describedby={stepTitleId(key)} onClick={() => setEditing(editing === k ? null : k)}>
        {isDone ? 'Edit' : start}
      </button>
    )
    switch (key) {
      case 'connect_repo':
      case 'code_scan':
        // Filtered out of the checklist; kept for exhaustiveness (API type still includes them).
        return null
      case 'verify_domain': {
        const dns = source('domain')
        if (isDone && dns) {
          return (
            <span className="flex shrink-0 items-center gap-2">
              <button type="button" className={actionButtonClass} onClick={() => { setKeepDomainResult(false); setDomainRevision((n) => n + 1); setEditing('domain') }}>
                Change
              </button>
              <a className={actionButtonClass} href={`https://${dns.externalRef}`} target="_blank" rel="noreferrer">View</a>
            </span>
          )
        }
        if (isDone || product.domainChallenge || product.noDomainKind) return null
        return (
          <button type="button" className={actionButtonClass} aria-expanded={editing === 'domain'} aria-describedby={stepTitleId(key)} onClick={() => setEditing(editing === 'domain' ? null : 'domain')}>
            Verify
          </button>
        )
      }
      case 'verify_revenue':
      case 'connect_revenue_source':
        if (isDone) return null
        return stripeOAuth ? <ConnectStripeButton product={product} label="Connect Stripe" /> : edit(key, 'Connect')
      case 'runbook':
        return edit('runbook', 'Add')
      case 'accounts':
        return edit('accounts', 'Start')
      case 'listing_copy':
        return edit('listing_copy', 'Start')
      case 'handover_terms':
        return edit('handover_terms', 'Sign')
      case 'channel_details':
        return edit('channel_details', 'Start')
      case 'channel_revenue_review':
        return edit('channel_revenue_review', product.channelReview?.status === 'pending' ? 'View' : 'Upload')
      case 'asking_price':
        return isDone ? null : (
          <button type="button" className={actionButtonClass} disabled={confirm.isPending || !product.listing} onClick={() => confirm.mutate(undefined)}
            title={product.listing ? undefined : 'Set a price on the right first'}>
            Confirm
          </button>
        )
      default: {
        const exhaustive: never = key
        return exhaustive
      }
    }
  }

  function editor(key: ReadinessKey): ReactNode {
    const close = () => {
      // The editor closes with the focused button inside it, so focus goes back to the step's own button.
      document.getElementById(stepButtonId(key))?.focus()
      setEditing(null)
      setKeepDomainResult(false)
    }
    if (key === 'verify_domain') {
      const done = product.readiness.find((item) => item.key === 'verify_domain')?.done ?? false
      const open = editing === 'domain' || keepDomainResult || (!done && product.domainChallenge !== null)
      return (
        <>
          {open && !product.noDomainKind && (
            <DomainVerify
              key={domainRevision}
              product={product}
              onDone={close}
              onLookupStart={() => setKeepDomainResult(true)}
            />
          )}
          {!done && <NoDomainControl product={product} />}
        </>
      )
    }
    if (editing !== key) return null
    switch (key) {
      case 'verify_revenue':
      case 'connect_revenue_source':
        return (
          <ul className="mt-4 space-y-4">
            <RevenueSourceRows product={product} />
          </ul>
        )
      case 'runbook':
        return <RunbookEditor product={product} onDone={close} />
      case 'accounts':
        return <ServicesEditor product={product} onDone={close} />
      case 'listing_copy':
        return <ListingCopyEditor product={product} onDone={close} />
      case 'handover_terms':
        return <HandoverTermsEditor product={product} onDone={close} />
      case 'channel_details':
        return <ChannelDetailsEditor product={product} onDone={close} />
      case 'channel_revenue_review':
        return <ChannelRevenueReview product={product} />
      default:
        return null
    }
  }

  return (
    <Panel>
      <div className="flex items-start justify-between gap-4">
        <div>
          <p className="font-mono text-sm text-slate-500">
            {product.name.toLowerCase()} · {columnLabel(product.column).toLowerCase()}
          </p>
          <h2 className="mt-1 text-3xl font-bold tracking-tight">Ready to list {product.name}?</h2>
        </div>
        <p className="font-mono text-lg whitespace-nowrap">{done} / {required.length} done</p>
      </div>
      <div className="mt-6 h-2.5 rounded-full bg-slate-100" role="progressbar" aria-label="Listing readiness"
        aria-valuemin={0} aria-valuemax={required.length} aria-valuenow={done}>
        <div className="h-full rounded-full bg-brand-600" style={{ width: `${required.length === 0 ? 0 : (done / required.length) * 100}%` }} />
      </div>

      <ul className="mt-6 divide-y divide-slate-200 border-t border-slate-200">
        {items.map((item) => (
          <li key={item.key} className="py-4">
            <div className="flex items-center gap-4">
              <span
                className={`flex size-7 shrink-0 items-center justify-center rounded-md ${item.done ? 'bg-brand-600 text-white' : 'border-2 border-slate-300'}`}
                aria-hidden="true"
              >
                {item.done && <CheckIcon className="size-4" />}
              </span>
              <div className="min-w-0 flex-1">
                <p id={stepTitleId(item.key)} className="text-[17px] font-medium">
                  {readinessTitle(item.key, product.stage)}
                  {item.key === 'verify_domain' && product.noDomainKind && !item.done && <UnverifiedDomainBadge className="ml-2" />}
                  {item.key === 'channel_revenue_review' && reviewNote && (
                    <span className="ml-2 rounded-full bg-orange-50 px-2.5 py-0.5 text-xs font-semibold text-orange-800">{reviewNote}</span>
                  )}
                  <span className="sr-only">{item.done ? ' (done)' : ' (to do)'}</span>
                </p>
                <p className="text-sm text-slate-500">{item.detail}</p>
              </div>
              {action(item.key, item.done)}
            </div>
            {editor(item.key)}
          </li>
        ))}
      </ul>

      <p className="mt-4 text-[15px] text-slate-600">
        Add at least one file to Financials and Metrics in the Data room. Buyers look there first. This does not block listing.
      </p>
      {confirm.error && (
        <p role="alert" className="mt-4 rounded-lg bg-red-50 p-3 text-sm text-red-700">{confirm.error.message}</p>
      )}
      <PlanStep product={product} left={left} onPublish={() => confirm.reset()} />
    </Panel>
  )
}

function OffersCard({ product }: { product: StudioProduct }) {
  return (
    <Panel>
      <div className="flex items-baseline justify-between gap-3">
        <h2 className="text-2xl font-bold tracking-tight">Offers</h2>
        <Link to={`/studio/offers?product=${product.id}`} className="text-[15px] font-semibold text-brand-600 hover:text-brand-800">
          History
        </Link>
      </div>
      {product.offers.length === 0 ? (
        <p className="mt-3 text-[15px] text-slate-600">No open offers yet. Buyers see this listing on the marketplace.</p>
      ) : (
        <ul className="mt-4 divide-y divide-slate-200">
          {product.offers.map((offer) => {
            const decidable = offer.awaiting === 'seller' && (product.listing?.status === 'published' || product.listing?.status === 'ended')
            return (
              <li key={offer.id} className="py-4">
                <div className="flex items-baseline justify-between gap-3">
                  <p className="font-semibold">{offer.buyerName}</p>
                  <p className="font-mono text-lg">{money(offer.amountCents, offer.currency)}</p>
                </div>
                {offer.history.length < 2 && offer.message && <p className="mt-1 text-[15px] text-slate-600">“{offer.message}”</p>}
                <OfferHistory offer={offer} me="seller" currency={offer.currency} />
                {decidable && (
                  <div className="mt-3">
                    <OfferDecision
                      offerId={offer.id}
                      productId={product.id}
                      productName={product.name}
                      supportDays={offer.proposedSupportDays ?? product.listing?.supportDays ?? 0}
                      nonCompeteMonths={product.listing?.nonCompeteMonths ?? 0}
                      currency={offer.currency}
                      amountCents={offer.amountCents}
                      useLoi={product.listing?.useLoi}
                      feeBps={product.listing?.feeBps}
                      assetType={product.assetType}
                    />
                  </div>
                )}
                {offer.awaiting === 'buyer' && (
                  <p className="mt-2 text-sm text-slate-500">You countered. It's the buyer's move.</p>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </Panel>
  )
}

/** What can change while a reviewer has the listing, and the way to take it back. */
function InReview({ productId }: { productId: string }) {
  const withdraw = useWithdrawFromReview(productId)
  return (
    <>
      <p className="mt-3 text-[15px] text-slate-600">
        A reviewer will look at your listing before buyers can see it. You can still edit its details while you wait, and we'll email you when it goes live.
        Its price, format, handover terms and buyer requirements are locked: withdraw it from review to change them, then submit it again.
      </p>
      <button
        type="button"
        aria-disabled={withdraw.isPending}
        onClick={() => {
          if (withdraw.isPending) return
          // This panel gives way to the checklist, so focus moves to the section that now holds it.
          withdraw.mutateAsync(undefined).then(
            () => document.getElementById('listing-tabpanel')?.focus(),
            () => undefined, // shown below
          )
        }}
        className="mt-4 rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50 aria-disabled:opacity-60"
      >
        {withdraw.isPending ? 'Withdrawing…' : 'Withdraw from review'}
      </button>
      {withdraw.error && <p role="alert" className="mt-3 text-sm text-red-700">{withdraw.error.message}</p>}
    </>
  )
}

function ListedPanel({ product }: { product: StudioProduct }) {
  const navigate = useNavigate()
  const { acceptHighBid, relist } = useEndedAuctionActions(product.id)
  const [signingBid, setSigningBid] = useState(false)
  const [counteringBid, setCounteringBid] = useState(false)
  const counterBid = useCounterHighBid(product.id)
  const signing = useSigning()
  const settings = usePublicSettings()
  const now = useNow(30_000)
  const l = product.listing
  const currency = l?.currency ?? 'USD'
  const threshold = settings.data?.loiThresholds[currency]
  const loi = Boolean(l?.useLoi || (threshold !== undefined && (l?.currentBidCents ?? 0) >= threshold))
  const status = l?.status
  const auction = l?.listingType === 'auction'
  const title =
    status === 'sold' ? `${product.name} is sold`
      : status === 'pending_review' ? `${product.name} is in review`
      : status === 'removed' ? `${product.name} was removed by Product Exit`
      : status === 'under_offer' ? `${product.name} is ${l?.underLoi ? 'under LOI' : 'under offer'}`
        : status === 'ended' ? `${product.name}'s auction has ended`
          : auction ? `${product.name} is up for auction` : `${product.name} is for sale`
  const reserveMet = l && l.currentBidCents !== null && l.reservePriceCents !== null && l.currentBidCents >= l.reservePriceCents
  const error = acceptHighBid.error ?? relist.error

  return (
    <Panel>
      <p className="font-mono text-sm text-slate-500">{product.name.toLowerCase()} · listed{auction ? ' · auction' : ''}</p>
      <h2 className="mt-1 text-3xl font-bold tracking-tight">{title}</h2>

      {auction && l && (
        <dl className="mt-5 grid gap-4 rounded-xl bg-slate-50 p-5 sm:grid-cols-3">
          <div>
            <dt className="text-sm text-slate-500">{l.currentBidCents === null ? 'Starting bid' : 'High bid'}</dt>
            <dd className="font-mono text-2xl">{money(l.currentBidCents ?? l.askingPriceCents, currency)}</dd>
          </div>
          <div>
            <dt className="text-sm text-slate-500">Bids</dt>
            <dd className="font-mono text-2xl">{l.bidCount}</dd>
          </div>
          <div>
            <dt className="text-sm text-slate-500">{status === 'published' ? 'Time left' : 'Minimum price'}</dt>
            <dd className="font-mono text-2xl">
              {status === 'published' && l.endsAt ? timeLeft(l.endsAt, now) : money(l.reservePriceCents ?? 0, currency)}
            </dd>
          </div>
          <p className="text-sm text-slate-600 sm:col-span-3">
            {reserveMet ? 'Your minimum price has been met.' : `Minimum price ${money(l.reservePriceCents ?? 0, currency)} not met yet.`}
          </p>
        </dl>
      )}

      {status === 'ended' ? (
        <>
          <p className="mt-4 text-[15px] text-slate-700">
            {l && l.bidCount > 0
              ? `Bidding ended at ${money(l.currentBidCents ?? 0, currency)}, below your minimum price. You can sell to the highest bidder anyway, or relist.`
              : 'The auction ended without any bids. Relist it, perhaps with a lower starting bid or as a fixed price.'}
          </p>
          <div className="mt-5 flex flex-wrap gap-3">
            {l && l.bidCount > 0 && !signingBid && (
              <button type="button" onClick={() => setSigningBid(true)}
                className="rounded-lg bg-brand-600 px-4 py-2 font-semibold text-white hover:bg-brand-700">
                {`Accept ${money(l.currentBidCents ?? 0, currency)}`}
              </button>
            )}
            {l && l.bidCount > 0 && signingBid && (
              <button type="button" disabled={acceptHighBid.isPending || (!loi && !signing.ready)}
                onClick={() => acceptHighBid.mutate(loi ? {} : signing.body, { onSuccess: (dealId) => navigate(`/deals/${dealId}`) })}
                className="rounded-lg bg-brand-600 px-4 py-2 font-semibold text-white hover:bg-brand-700 disabled:opacity-60">
                {acceptHighBid.isPending ? 'Opening deal…' : loi ? 'Open letter of intent' : 'Sign and open deal'}
              </button>
            )}
            {l && l.bidCount > 0 && (
              <button type="button" onClick={() => setCounteringBid(true)}
                className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">
                Counter the high bidder
              </button>
            )}
            <button type="button" disabled={relist.isPending} onClick={() => relist.mutate(undefined)}
              className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50 disabled:opacity-60">
              {relist.isPending ? 'Relisting…' : 'Relist'}
            </button>
          </div>
          {counteringBid && l && (
            <CounterDialog
              title="Counter the high bidder"
              currency={l.currency}
              currentCents={l.reservePriceCents ?? l.currentBidCents ?? l.askingPriceCents}
              counter={counterBid}
              assetType={product.assetType}
              onClose={() => setCounteringBid(false)}
            />
          )}
          {signingBid && l && (
            <div className="mt-4 max-w-xl">
              <FeeSummary priceCents={l.currentBidCents} currency={l.currency} feeBps={l.feeBps ?? settings.data?.successFeeBps} escrowFeePayer={settings.data?.escrowFeePayer} />
            </div>
          )}
          {signingBid && l && !loi && (
            <div className="mt-4 max-w-xl space-y-3">
              <p className="text-sm text-slate-600">Selling to the highest bidder signs this contract. The buyer signs it in the deal room.</p>
              {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it */}
              <pre tabIndex={0} className="focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none max-h-48 overflow-y-auto whitespace-pre-wrap rounded-lg border border-slate-200 bg-slate-50 p-3 text-sm leading-relaxed text-slate-700">
                {handoverContract(product.name, l.supportDays ?? 0, l.nonCompeteMonths ?? 0)}
              </pre>
              <SignatureFields signing={signing} />
            </div>
          )}
          {signingBid && l && loi && (
            <p className="mt-4 max-w-xl text-sm text-slate-600">
              This sale opens a letter of intent. It is non-binding except for exclusivity and confidentiality. You both sign it in the deal room.
            </p>
          )}
        </>
      ) : status === 'sold' ? (
        <p className="mt-3 text-[15px] text-slate-600">
          This product was sold, so it can't be edited or relisted.
        </p>
      ) : (status === 'published' || status === 'under_offer') && (
        <p className="mt-3 text-[15px] text-slate-600">
          {status === 'published'
            ? `Your listing is live. You can edit its details${product.assetType === 'social_channel' ? '' : ', stats'} and logo below; you can lower the price but not raise it, and the handover terms are locked while it is listed.`
            : 'The listing is frozen while a deal is in progress.'}
        </p>
      )}
      {status === 'published' && !auction && l && (
        <LowerPriceCard productId={product.id} askingPriceCents={l.askingPriceCents} currency={l.currency} />
      )}
      {status === 'pending_review' && <InReview productId={product.id} />}
      {status === 'removed' && (
        <div role="alert" className="mt-3 rounded-xl border border-red-200 bg-red-50 p-4 text-[15px] text-red-900">
          <p className="font-semibold">Removed by Product Exit: {l?.removalReason}</p>
          <p className="mt-1">Editing and publishing are turned off. Reply to the email we sent if you think this is a mistake.</p>
        </div>
      )}
      {error && <p role="alert" className="mt-3 text-sm text-red-700">{error.message}</p>}

      <div className="mt-5 flex flex-wrap gap-3">
        {l && status !== 'ended' && status !== 'pending_review' && status !== 'removed' && (
          <Link to={`/listings/${l.id}`} className="press rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">
            View listing
          </Link>
        )}
        {product.activeDealId && (
          <Link to={`/deals/${product.activeDealId}`} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft">
            Open deal room
          </Link>
        )}
        {status === 'published' && l && !(auction && l.bidCount > 0) && <WithdrawListing productId={product.id} openOffers={product.offers.length} />}
      </div>
    </Panel>
  )
}

const SECTION_TABS = ['listing', 'data', 'analytics'] as const

function ProductDetail({ id }: { id: string }) {
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const tabParam = params.get('tab')
  const tab = tabParam === 'data' || tabParam === 'analytics' ? tabParam : 'listing'
  const product = useStudioProduct(id)
  if (product.isPending) return <p className="text-slate-500 animate-loading">Loading…</p>
  if (product.isLoadingError) return <p role="alert" className="text-red-700">{product.error.message}</p>
  const p = product.data
  const listed = p.column === 'listed'
  // A channel has no code, company, billing connector or SaaS metrics, so their cards don't apply.
  const channel = p.assetType === 'social_channel'

  function selectTab(next: 'listing' | 'data' | 'analytics') {
    const nextParams = new URLSearchParams(params)
    if (next !== 'listing') nextParams.set('tab', next)
    else nextParams.delete('tab')
    setParams(nextParams, { replace: true })
  }

  return (
    <div>
      <div role="tablist" aria-label="Listing sections" className="mb-6 flex gap-2">
        {SECTION_TABS.map((key, index) => (
          <button
            key={key}
            type="button"
            role="tab"
            id={`listing-tab-${key}`}
            aria-controls="listing-tabpanel"
            aria-selected={tab === key}
            tabIndex={tab === key ? 0 : -1}
            onClick={() => selectTab(key)}
            onKeyDown={(e) => {
              // Arrow keys move between tabs, as on any tab strip.
              const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0
              if (step === 0) return
              e.preventDefault()
              const next = SECTION_TABS[(index + step + SECTION_TABS.length) % SECTION_TABS.length]!
              selectTab(next)
              document.getElementById(`listing-tab-${next}`)?.focus()
            }}
            className={`rounded-lg px-4 py-2 text-[15px] font-semibold ${tab === key ? 'bg-ink text-white' : 'bg-white text-slate-700 ring-1 ring-slate-200 hover:bg-slate-50'}`}
          >
            {key === 'listing' ? 'Listing' : key === 'data' ? 'Data room' : 'Analytics'}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="listing-tabpanel" tabIndex={-1} className="outline-none" aria-labelledby={`listing-tab-${tab}`}>
      {tab === 'analytics' ? <ListingAnalyticsPanel productId={id} /> : tab === 'data' ? <DataRoomManage productId={id} /> : (
    <div className="grid gap-6 xl:grid-cols-[1fr_26rem]">
      <div className="min-w-0 space-y-6">
        {p.listing?.status === 'draft' && p.listing.reviewNote && (
          <div role="status" className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-[15px] text-amber-900">
            <p className="font-semibold">A reviewer asked for changes before your listing can go live:</p>
            <p className="mt-1 whitespace-pre-wrap">{p.listing.reviewNote}</p>
          </div>
        )}
        {listed ? <ListedPanel product={p} /> : <ReadinessChecklist product={p} />}
        <ListingContentPanel product={p} />
      </div>
      <div className="space-y-6">
        <FeatureCard product={p} />
        <ListingBoostCard productId={p.id} />
        {!channel && <RevenueHandoverCard product={p} />}
        {listed && ((p.listing?.status === 'published' && p.listing.listingType === 'fixed_price') || (p.listing?.status === 'ended' && p.offers.length > 0)) && <OffersCard product={p} />}
        {p.listing?.status === 'published' && <MatchesCard productId={p.id} />}
        <PriceCard
          key={[p.listing?.listingType, p.listing?.askingPriceCents ?? p.suggestedPriceCents, p.listing?.reservePriceCents, p.listing?.auctionDays].join('-')}
          product={p}
        />
        {!channel && p.listing && <SaleTypesCard productId={p.id} current={p.listing.saleTypesAccepted} locked={p.listing.status === 'sold'} />}
        {!channel && <ValuationReportCard productId={p.id} />}
        {listed && <ReviewerActivityCard productId={p.id} />}
        {p.listing && <ManagedSaleForm productId={p.id} askingPriceCents={p.listing.askingPriceCents} currency={p.listing.currency} />}
        <EarlyAccessCard product={p} />
        <SocialPostsCard product={p} />
        <BuyerRequirementsCard product={p} />
        {!channel && <GitHubCard product={p} />}
        <Panel>
          <h2 className="text-xl font-bold tracking-tight">Delete listing</h2>
          <p className="mt-1 mb-3 text-[15px] text-slate-600">Permanently removes this product and its listing. This can't be undone.</p>
          <DeleteListingButton productId={p.id} name={p.name} blockedReason={p.deleteBlockedReason} onDeleted={() => navigate('/studio')} />
        </Panel>
      </div>
    </div>
      )}
      </div>
    </div>
  )
}

/** One listing: readiness, price, sources, and offers. */
export function StudioListingPage() {
  const { productId = '' } = useParams()
  return (
    <div>
      <Link to="/studio" className="text-[15px] font-semibold text-slate-600 hover:text-ink">All listings</Link>
      <div className="mt-6">
        <ProductDetail id={productId} />
      </div>
    </div>
  )
}
