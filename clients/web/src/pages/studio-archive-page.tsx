import { Link, useParams } from 'react-router'
import { longDate, money } from '../lib/format'
import {
  useArchiveDisconnectApiKey,
  useArchiveDisconnectPlausible,
  useArchiveDisconnectStripe,
  useStudioArchive,
  useStudioArchiveProduct,
  type ApiKeySourceKind,
} from '../features/studio/api'
import { listingStatusLabel } from '../features/studio/labels'
import type { Source, SourceKind, StudioProduct, StudioProductCard } from '../features/studio/schemas'

function sourceLabel(kind: SourceKind): string {
  switch (kind) {
    case 'github':
      return 'GitHub'
    case 'stripe':
      return 'Stripe'
    case 'paddle':
      return 'Paddle'
    case 'lemon_squeezy':
      return 'Lemon Squeezy'
    case 'dodo_payments':
      return 'Dodo Payments'
    case 'plausible':
      return 'Plausible'
    case 'domain':
      return 'Domain'
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

function isRevenueKind(kind: SourceKind): kind is ApiKeySourceKind | 'stripe' {
  switch (kind) {
    case 'stripe':
    case 'paddle':
    case 'lemon_squeezy':
    case 'dodo_payments':
      return true
    case 'github':
    case 'plausible':
    case 'domain':
      return false
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

/** One sold product on the archive list. */
function ArchiveRow({ product }: { product: StudioProductCard }) {
  const price = product.salePriceCents
  return (
    <li>
      <Link
        to={`/studio/archive/${product.id}`}
        className="-mx-3 flex flex-wrap items-center gap-x-6 gap-y-2 rounded-xl px-3 py-5 hover:bg-slate-50"
      >
        <div className="min-w-0 flex-1 basis-60">
          <p className="text-lg font-semibold">{product.name}</p>
          <p className="mt-0.5 text-sm text-slate-500">{product.tagline || 'Sold'}</p>
        </div>
        <div className="w-36">
          <p className="text-sm text-slate-500">{product.listingStatus ? listingStatusLabel(product.listingStatus) : 'Sold'}</p>
          <p className="font-mono text-lg">{price != null ? money(price, product.saleCurrency ?? product.currency ?? 'USD') : '—'}</p>
        </div>
        <span className="text-[15px] font-semibold text-brand-600">View archive</span>
      </Link>
    </li>
  )
}

/** Studio → Sold archive: products transferred to their buyers. */
export function StudioArchivePage() {
  const archive = useStudioArchive()
  const products = archive.data ?? []

  return (
    <div>
      <h1 className="font-display text-5xl">Sold archive</h1>
      <p className="mt-2 max-w-2xl text-lg text-slate-600">
        Products you've sold. They belong to the buyer now. This copy is read-only, and a sold product can't be listed again.
      </p>
      {archive.isPending ? (
        <p className="mt-10 text-slate-500 animate-loading">Loading your archive…</p>
      ) : archive.isLoadingError ? (
        <p role="alert" className="mt-10 text-red-700">{archive.error.message}</p>
      ) : products.length === 0 ? (
        <section className="mt-8 rounded-2xl border border-slate-200 bg-white p-7">
          <h2 className="text-2xl font-bold tracking-tight">Nothing sold yet</h2>
          <p className="mt-2 text-slate-600">
            When a sale completes, the product moves to the buyer and a read-only copy stays here.
          </p>
        </section>
      ) : (
        <section className="mt-8 rounded-2xl border border-slate-200 bg-white px-7 py-5">
          <ul className="divide-y divide-slate-200">
            {products.map((product) => (
              <ArchiveRow key={product.id} product={product} />
            ))}
          </ul>
        </section>
      )}
    </div>
  )
}

function DisconnectRevenue({ product, source }: { product: StudioProduct; source: Source }) {
  const stripe = useArchiveDisconnectStripe(product.id)
  const paddle = useArchiveDisconnectApiKey(product.id, 'paddle')
  const lemon = useArchiveDisconnectApiKey(product.id, 'lemon_squeezy')
  const dodo = useArchiveDisconnectApiKey(product.id, 'dodo_payments')
  const plausible = useArchiveDisconnectPlausible(product.id)
  const pending = stripe.isPending || paddle.isPending || lemon.isPending || dodo.isPending || plausible.isPending
  const error = stripe.error ?? paddle.error ?? lemon.error ?? dodo.error ?? plausible.error
  const disconnect = () => {
    const name = sourceLabel(source.kind)
    if (!window.confirm(`Disconnect ${name}? The buyer never receives this access. Past months stay, marked as no longer verified.`)) return
    switch (source.kind) {
      case 'stripe':
        stripe.mutate()
        return
      case 'paddle':
        paddle.mutate()
        return
      case 'lemon_squeezy':
        lemon.mutate()
        return
      case 'dodo_payments':
        dodo.mutate()
        return
      case 'plausible':
        plausible.mutate()
        return
      case 'github':
      case 'domain':
        return
      default: {
        const exhaustive: never = source.kind
        return exhaustive
      }
    }
  }
  if (source.disconnectedAt && source.retiredAt && isRevenueKind(source.kind)) {
    return (
      <p role="note" className="mt-2 rounded-lg bg-slate-50 p-2.5 text-sm text-slate-700">
        Disconnected automatically on {longDate(source.retiredAt)}: no earnout needs it any more, and we deleted the access we held.{' '}
        {source.kind === 'stripe'
          ? 'To be sure, remove Product Exit under Settings > Connected apps in Stripe.'
          : `Also delete the API key you gave us in ${sourceLabel(source.kind)}.`}
      </p>
    )
  }
  if (source.disconnectedAt || (!isRevenueKind(source.kind) && source.kind !== 'plausible')) return null
  return (
    <div className="mt-2">
      {source.heldForEarnout && (
        <p role="note" className="rounded-lg bg-slate-50 p-2.5 text-sm text-slate-700">
          This connection still feeds the earnout measurements. It is disconnected automatically after the last one, and the buyer never receives it.
        </p>
      )}
      {source.promptDisconnect && (
        <p role="note" className="rounded-lg bg-brand-50 p-2.5 text-sm text-brand-800">
          {isRevenueKind(source.kind)
            ? `This product sold and no earnout needs ${sourceLabel(source.kind)} any more, so it is disconnected automatically within a few minutes. You can disconnect it now. The buyer never receives this access.`
            : `This product sold. Disconnect ${sourceLabel(source.kind)} when you no longer need it for an earnout. The buyer does not receive this access, and the connection stays until you remove it.`}
        </p>
      )}
      <button
        type="button"
        className="press mt-2 inline-flex h-9 items-center rounded-lg border border-slate-300 bg-white px-3 text-sm font-semibold text-brand-700 hover:border-brand-300 hover:bg-brand-50 disabled:text-slate-400"
        disabled={pending}
        onClick={disconnect}
      >
        {pending ? 'Disconnecting…' : `Disconnect ${sourceLabel(source.kind)}`}
      </button>
      {error && <p role="alert" className="mt-2 text-sm text-red-700">{error.message}</p>}
    </div>
  )
}

/** One archived product: summary, deal room, and the seller's revenue disconnect. */
export function StudioArchiveProductPage() {
  const { productId } = useParams()
  const archive = useStudioArchiveProduct(productId ?? null)
  const product = archive.data

  return (
    <div>
      <Link to="/studio/archive" className="text-sm font-semibold text-brand-600 hover:text-brand-800">
        Sold archive
      </Link>
      {archive.isPending ? (
        <p className="mt-8 text-slate-500 animate-loading">Loading…</p>
      ) : archive.isLoadingError || !product ? (
        <p role="alert" className="mt-8 text-red-700">{archive.error?.message ?? 'That sold product isn’t in your archive.'}</p>
      ) : (
        <>
          <h1 className="mt-3 font-display text-5xl">{product.name}</h1>
          <p className="mt-2 max-w-2xl text-lg text-slate-600">
            Read-only. This product belongs to the buyer, and it can’t be edited or listed again.
          </p>
          {product.tagline && <p className="mt-6 text-lg">{product.tagline}</p>}
          {product.description && <p className="mt-3 max-w-2xl whitespace-pre-wrap text-slate-700">{product.description}</p>}
          <dl className="mt-8 grid max-w-xl gap-4 sm:grid-cols-2">
            <div className="rounded-2xl border border-slate-200 bg-white p-5">
              <dt className="text-sm text-slate-500">Sale price</dt>
              <dd className="mt-1 font-mono text-2xl">
                {product.salePriceCents !== null ? money(product.salePriceCents, product.saleCurrency ?? product.listing?.currency ?? 'USD') : '—'}
              </dd>
            </div>
            <div className="rounded-2xl border border-slate-200 bg-white p-5">
              <dt className="text-sm text-slate-500">Listing</dt>
              <dd className="mt-1 text-2xl font-semibold">
                {product.listing ? listingStatusLabel(product.listing.status) : 'Sold'}
              </dd>
            </div>
          </dl>
          {product.activeDealId && (
            <p className="mt-6">
              <Link to={`/deals/${product.activeDealId}`} className="font-semibold text-brand-600 hover:text-brand-800">
                Open the deal room
              </Link>
            </p>
          )}
          {product.sources.length > 0 && (
            <section className="mt-10 max-w-xl">
              <h2 className="text-2xl font-bold tracking-tight">Connections</h2>
              <ul className="mt-3 divide-y divide-slate-200 rounded-2xl border border-slate-200 bg-white px-5">
                {product.sources.map((source) => (
                  <li key={source.kind} className="py-4">
                    <p className="font-medium">{sourceLabel(source.kind)}</p>
                    <p className="truncate text-sm text-slate-500">{source.externalRef}</p>
                    <DisconnectRevenue product={product} source={source} />
                  </li>
                ))}
              </ul>
            </section>
          )}
        </>
      )}
    </div>
  )
}
