import { useState, type ComponentType, type ReactNode, type SVGProps } from 'react'
import { Link, Navigate, useSearchParams } from 'react-router'
import { BrowserIcon, BuildingIcon, CheckIcon, CodeIcon, ExtensionIcon, PhoneIcon, VideoIcon } from '../components/icons'
import { AppDownload } from '../features/app/app-download'
import { useAuth } from '../features/auth/auth-context'
import { useDisplayCurrency } from '../features/currency/use-display-currency'
import { useListingsPage } from '../features/marketplace/api'
import { BROWSE_PATH, browseUrl } from '../features/marketplace/browse-url'
import { useBuyerUpdatesAction, useSellAction } from '../features/marketplace/calls-to-action'
import { emptyFilters, readFilters, writeFilters } from '../features/marketplace/filters'
import { HeroSearch } from '../features/marketplace/hero-search'
import { withKind, type ListingKind } from '../features/marketplace/kind'
import { KindTabs } from '../features/marketplace/kind-tabs'
import { ListingCard, ListingCardSkeleton } from '../features/marketplace/listing-card'
import { NoSupply } from '../features/marketplace/no-supply'
import type { AssetType } from '../features/marketplace/schemas'
import { DigestForm } from '../features/newsletter/digest-form'
import { BuyerOnboarding } from '../features/onboarding/panel'
import { formatBps, usePublicSettings } from '../features/platform/api'
import { FeaturedStrip } from '../features/promotions/featured-strip'
import { WaitlistPanel } from '../features/waitlist/waitlist-panel'
import { HERO_SCOPE } from '../lib/positioning'

const wrap = 'mx-auto max-w-7xl px-6 lg:px-10'
const lightButton = 'press inline-flex min-h-12 items-center rounded-lg bg-white px-5 font-semibold text-ink hover:bg-slate-200'
const ghostButton = 'press inline-flex min-h-12 items-center rounded-lg border border-white/30 px-5 font-semibold text-white hover:bg-white/10'
const darkButton = 'press inline-flex min-h-12 items-center rounded-lg bg-ink px-5 font-semibold text-white hover:bg-ink-soft'

/** YouTube's 7-day wait for a new owner makes a channel's inspection longer (service/offers.go). */
const CHANNEL_INSPECTION_DAYS = 14

/** The homepage: what Product Exit is, and a taste of what's for sale. The whole marketplace is /listings. */
export function HomePage() {
  const settings = usePublicSettings()
  const [params] = useSearchParams()
  // The marketplace used to be here, so filtered links to it still arrive.
  if (writeFilters(readFilters(params)).size > 0) return <Navigate to={`${BROWSE_PATH}?${params}`} replace />
  if (settings.data?.waitlistMode) return <WaitlistPanel />
  const channelsOn = settings.data?.channelListingsEnabled ?? false
  return (
    <>
      <Hero channelsOn={channelsOn} />
      <Digest />
      <BuyerOnboarding className={`${wrap} py-10`} />
      <Types channelsOn={channelsOn} />
      <FeaturedStrip className={`${wrap} pt-16`} />
      <Sample channelsOn={channelsOn} />
      <Selling channelsOn={channelsOn} />
      <Terms channelsOn={channelsOn} />
      <AppDownload />
      <Updates />
    </>
  )
}

/** The weekly digest signup, for visitors only: a member has the setting in their account. */
function Digest() {
  const auth = useAuth()
  const settings = usePublicSettings()
  if (auth.status === 'authenticated') return null
  // Not before the settings say this isn't the waitlist (this can render with
  // them just before the page does). Its space is kept, so the page below doesn't jump.
  const ready = auth.status !== 'loading' && settings.data?.waitlistMode === false
  return (
    <section aria-labelledby={ready ? 'digest-heading' : undefined} className="min-h-76 bg-brand-600 text-white sm:min-h-58 lg:min-h-36.5">
      {ready && (
        <div className={`${wrap} grid grid-cols-[minmax(0,1fr)] items-center gap-x-14 gap-y-5 py-8 lg:grid-cols-[1.25fr_1fr]`}>
          <div>
            <h2 id="digest-heading" className="font-display text-2xl sm:text-3xl">New listings in your inbox, every Monday</h2>
            <p className="mt-1.5 text-brand-100">The week’s listings, recent sales and one guide. No account needed.</p>
          </div>
          <DigestForm source="homepage" inline />
        </div>
      )}
    </section>
  )
}

function Hero({ channelsOn }: { channelsOn: boolean }) {
  const sell = useSellAction('List yours for free')
  return (
    <section className="bg-ink text-white">
      <div className={`${wrap} grid gap-12 py-14 lg:grid-cols-[1.25fr_1fr] lg:items-center lg:gap-14 lg:py-20`}>
        <div className="min-w-0">
          <h1 className="font-display text-[2.1rem] leading-[1.05] sm:text-6xl">
            Sell what you built.
            <br />
            Buy your head start.
          </h1>
          <p className="mt-6 max-w-xl text-lg leading-relaxed text-slate-300">
            {HERO_SCOPE} Buyers pay into escrow, sellers hand over through a guided checklist, and the money moves once the buyer
            confirms.
          </p>
          <HeroSearch kindPicker={channelsOn} className="mt-8 max-w-2xl" />
          <div className="mt-6 flex flex-wrap gap-3">
            <Link to={BROWSE_PATH} className={lightButton}>Browse listings</Link>
            <Link to={sell.to} className={ghostButton}>{sell.label}</Link>
          </div>
        </div>
        <Handover channelsOn={channelsOn} />
      </div>
    </section>
  )
}

type Step = { title: string; body: string }

// The same steps as the deal room's checklist (handoverItems and channelHandoverItems in service/offers.go).
const softwareSteps: Step[] = [
  { title: 'Code repository', body: 'Transferred to the buyer with its full history' },
  { title: 'Hosting and infrastructure', body: 'Servers, databases and the accounts behind them' },
  { title: 'Domain', body: 'Transferred at the registrar' },
  { title: 'Payments and subscriptions', body: 'Whatever bills the customers moves too' },
  { title: 'Customer list and brand files', body: 'Handed over and confirmed by the buyer' },
]
const channelSteps: Step[] = [
  { title: 'Channel on a Brand Account', body: 'The only way YouTube lets a channel change owner' },
  { title: 'Buyer added as an owner', body: 'This starts YouTube’s 7-day wait' },
  { title: 'Primary ownership transferred', body: 'The buyer now controls the channel' },
  { title: 'Old access removed', body: 'Only people the buyer chose can get in' },
  { title: 'Buyer’s AdSense and the channel files', body: 'New earnings reach the buyer, with source videos and artwork' },
]

function Handover({ channelsOn }: { channelsOn: boolean }) {
  const [picked, setPicked] = useState<'software' | 'channel'>('software')
  const kind = channelsOn ? picked : 'software'
  return (
    <div id="how-it-works" className="min-w-0 scroll-mt-24 rounded-2xl bg-white p-6 text-ink sm:p-7">
      <h2 className="text-xl font-extrabold tracking-tight">What changes hands</h2>
      {channelsOn && (
        <div role="group" aria-label="What is being sold" className="mt-4 grid grid-cols-2 gap-1 rounded-xl bg-brand-100 p-1">
          {(['software', 'channel'] as const).map((k) => (
            <button
              key={k}
              type="button"
              aria-pressed={k === kind}
              onClick={() => setPicked(k)}
              className={`min-h-11 rounded-lg px-2 text-[15px] font-semibold ${k === kind ? 'bg-brand-600 text-white' : 'text-brand-800 hover:bg-brand-200'}`}
            >
              {k === 'software' ? 'Software' : 'YouTube channel'}
            </button>
          ))}
        </div>
      )}
      <ol className="mt-2 divide-y divide-slate-200">
        {(kind === 'software' ? softwareSteps : channelSteps).map((step) => (
          <li key={step.title} className="flex gap-3.5 py-3.5">
            <span className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-full bg-brand-600 text-white">
              <CheckIcon className="size-3.5" strokeWidth={3} />
            </span>
            <span>
              <span className="block font-semibold">{step.title}</span>
              <span className="block text-sm leading-snug text-slate-600">{step.body}</span>
            </span>
          </li>
        ))}
      </ol>
      <p className="border-t border-slate-200 pt-4 font-semibold">Buyer confirms, then escrow pays the seller.</p>
    </div>
  )
}

type Tile = { type: AssetType; icon: ComponentType<SVGProps<SVGSVGElement>>; title: string; body: string }

const tiles: Tile[] = [
  { type: 'web_app', icon: BrowserIcon, title: 'Web apps', body: 'SaaS, tools and sites with a product behind them' },
  { type: 'mobile_app', icon: PhoneIcon, title: 'Mobile apps', body: 'iOS and Android, with the store listing' },
  { type: 'social_channel', icon: VideoIcon, title: 'YouTube channels', body: 'The audience, the videos and the channel itself' },
  { type: 'browser_extension', icon: ExtensionIcon, title: 'Browser extensions', body: 'Small products that live where people work' },
  { type: 'api', icon: CodeIcon, title: 'APIs', body: 'Services that other products build on' },
  { type: 'company', icon: BuildingIcon, title: 'Whole companies', body: 'Buy the shares, not only the product' },
]

function Types({ channelsOn }: { channelsOn: boolean }) {
  return (
    <section aria-labelledby="types-heading" className="bg-brand-50">
      <div className={`${wrap} py-14`}>
        <h2 id="types-heading" className="font-display text-3xl sm:text-4xl">Pick up where someone left off</h2>
        <ul className="mt-7 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {tiles.filter((t) => t.type !== 'social_channel' || channelsOn).map(({ type, icon: TileIcon, title, body }) => (
            <li key={type}>
              <Link
                to={browseUrl({ ...emptyFilters, assetTypes: [type] })}
                className="flex h-full gap-4 rounded-2xl border border-slate-200 bg-white p-5 hover:border-brand-300"
              >
                <TileIcon className="size-7 shrink-0 text-brand-600" />
                <span>
                  <span className="block text-lg font-bold tracking-tight">{title}</span>
                  <span className="mt-0.5 block text-[15px] leading-snug text-slate-600">{body}</span>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

const SAMPLE_SIZE = 6

/** The newest few listings, and the way to the rest. */
function Sample({ channelsOn }: { channelsOn: boolean }) {
  const [kind, setKind] = useState<ListingKind>('all')
  const currency = useDisplayCurrency() ?? null
  const filters = withKind(emptyFilters, kind)
  const listings = useListingsPage({ ...filters, currency }, { pageSize: SAMPLE_SIZE })
  const found = listings.data?.listings ?? []
  const total = listings.data?.total ?? 0
  const noSupply = kind === 'all' && listings.isSuccess && !listings.isPlaceholderData && total === 0

  // Invite channel sellers in the last place while no channel is on show.
  const invite = channelsOn && kind !== 'software' && listings.isSuccess && !found.some((l) => l.assetType === 'social_channel')
  const shown = invite ? found.slice(0, SAMPLE_SIZE - 1) : found

  return (
    <section id="listings" aria-labelledby="listings-heading" className={`${wrap} scroll-mt-20 py-16`}>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <h2 id="listings-heading" className="font-display text-3xl sm:text-4xl">For sale now</h2>
        {channelsOn && !noSupply && <KindTabs value={kind} onChange={setKind} />}
      </div>
      {noSupply ? <NoSupply /> : listings.isPending ? (
        <div className="mt-7 grid gap-5 md:grid-cols-2 xl:grid-cols-3" aria-busy="true" aria-label="Loading listings">
          {Array.from({ length: 3 }, (_, i) => <ListingCardSkeleton key={i} />)}
        </div>
      ) : listings.isLoadingError ? (
        <div role="alert" className="mt-7 rounded-xl border border-red-200 bg-red-50 p-8 text-center">
          <p className="font-semibold text-red-800">We couldn't load listings.</p>
          <button
            type="button"
            onClick={() => void listings.refetch()}
            className="mt-4 rounded-lg bg-white px-4 py-2 text-sm font-semibold text-red-800 ring-1 ring-red-200 hover:bg-red-100"
          >
            Try again
          </button>
        </div>
      ) : (
        <>
          <ul className={`mt-7 grid gap-5 transition-opacity duration-200 md:grid-cols-2 xl:grid-cols-3 ${listings.isPlaceholderData ? 'opacity-60' : ''}`}>
            {shown.map((l) => <li key={l.id} className="flex"><ListingCard listing={l} /></li>)}
            {invite && <li className="flex"><ChannelInvite first={kind === 'channel'} /></li>}
          </ul>
          {total > 0 && (
            <div className="mt-9 text-center">
              <Link to={browseUrl(filters)} className={darkButton}>
                {total > shown.length ? `See all ${total.toLocaleString('en-US')} listings` : 'Search and filter listings'}
              </Link>
            </div>
          )}
        </>
      )}
    </section>
  )
}

/** `first`: no channel is listed at all. */
function ChannelInvite({ first }: { first: boolean }) {
  const sell = useSellAction('List your channel')
  return (
    <div className="flex w-full flex-col rounded-2xl bg-brand-100 p-7">
      <h3 className="text-2xl leading-tight font-extrabold tracking-tight">Run a YouTube channel?</h3>
      <p className="mt-3 leading-relaxed text-ink-soft">{first ? "None are listed right now, so yours would be the first that buyers see." : 'List it here, next to software, and sell it with escrow and a guided handover.'}</p>
      <div className="mt-auto pt-6"><Link to={sell.to} className={darkButton}>{sell.label}</Link></div>
    </div>
  )
}

function Selling({ channelsOn }: { channelsOn: boolean }) {
  const software = useSellAction('List your software')
  const channel = useSellAction('List your channel')
  return (
    <section aria-labelledby="selling-heading" className="bg-brand-600 text-white">
      <div className={`${wrap} py-16 lg:py-20`}>
        <h2 id="selling-heading" className="font-display max-w-2xl text-3xl leading-tight sm:text-4xl">
          Ready to move on? Show buyers something they can trust.
        </h2>
        <div className="mt-9 grid gap-5 lg:auto-cols-fr lg:grid-flow-col">
          <SellCard
            icon={BrowserIcon}
            title="Selling software"
            intro="Earning already or not yet, you can list it."
            points={[
              'Connect Stripe, Paddle, Lemon Squeezy or Dodo Payments and buyers see revenue from the source',
              'Prove you own the domain, and link GitHub so buyers can see the code is real',
              'Hand over the repo, hosting, domain and customers step by step',
            ]}
            action={<Link to={software.to} className={darkButton}>{software.label}</Link>}
          />
          {channelsOn && (
            <SellCard
              icon={VideoIcon}
              title="Selling a YouTube channel"
              intro="Your subscribers, views and revenue in one listing."
              points={[
                'Upload your revenue exports. Our staff review them, and your listing shows the date',
                'Your exports stay private. Buyers never see the files',
                'Move the channel through a Brand Account, with YouTube’s 7-day wait built into the deal',
              ]}
              action={<Link to={channel.to} className={darkButton}>{channel.label}</Link>}
            />
          )}
        </div>
      </div>
    </section>
  )
}

function SellCard({ icon: CardIcon, title, intro, points, action }: {
  icon: ComponentType<SVGProps<SVGSVGElement>>
  title: string
  intro: string
  points: string[]
  action: ReactNode
}) {
  return (
    <div className="flex min-w-0 flex-col rounded-2xl bg-white p-7 text-ink sm:p-9">
      <CardIcon className="size-8 text-brand-600" />
      <h3 className="mt-4 text-2xl font-extrabold tracking-tight">{title}</h3>
      <p className="mt-2 text-slate-600">{intro}</p>
      <ul className="mt-5 space-y-3">
        {points.map((p) => (
          <li key={p} className="flex gap-3 leading-relaxed">
            <CheckIcon className="mt-1 size-5 shrink-0 text-brand-600" />
            {p}
          </li>
        ))}
      </ul>
      <div className="mt-auto pt-7">{action}</div>
    </div>
  )
}

function Terms({ channelsOn }: { channelsOn: boolean }) {
  const settings = usePublicSettings().data
  const fee = settings ? formatBps(settings.successFeeBps, 'en-US') : null
  const days = settings?.minInspectionDays ?? 7
  const facts = [
    {
      id: 'pricing',
      figure: fee ?? 'Success fee',
      title: 'Paid only when it sells',
      body: fee ? `Free to list. ${fee} of the final sale price when a deal closes.` : 'Free to list. A percentage of the final sale price when a deal closes.',
    },
    { figure: 'Escrow', title: 'On every deal', body: 'Escrow.com holds the buyer’s money while everything on the checklist is handed over.' },
    {
      figure: `${days}+ days`,
      title: 'To check what you bought',
      body: channelsOn
        ? `At least ${days} days to inspect software, and at least ${Math.max(days, CHANNEL_INSPECTION_DAYS)} for a YouTube channel.`
        : `At least ${days} days to inspect everything before the money moves.`,
    },
  ]
  return (
    <section aria-label="Fees and protection">
      <div className={`${wrap} grid gap-10 py-16 md:grid-cols-3`}>
        {facts.map((f) => (
          <div key={f.title} id={f.id} className="scroll-mt-24">
            <p className="font-display text-5xl">{f.figure}</p>
            <h2 className="mt-3 text-lg font-bold">{f.title}</h2>
            <p className="mt-1.5 leading-relaxed text-slate-600">{f.body}</p>
          </div>
        ))}
      </div>
    </section>
  )
}

function Updates() {
  const updates = useBuyerUpdatesAction('homepage')
  return (
    <section aria-labelledby="updates-heading" className="bg-ink text-white">
      <div className={`${wrap} flex flex-wrap items-center justify-between gap-7 py-14`}>
        <div className="max-w-xl">
          <h2 id="updates-heading" className="font-display text-3xl sm:text-4xl">Not ready yet? Watch the market.</h2>
          <p className="mt-3 text-lg leading-relaxed text-slate-300">
            Get new listings by email every Monday, or estimate what your software could sell for.
          </p>
        </div>
        <div className="flex flex-wrap gap-3">
          <Link to={updates.to} className={lightButton}>{updates.label}</Link>
          <Link to="/valuation" className={ghostButton}>Value your software</Link>
        </div>
      </div>
    </section>
  )
}
