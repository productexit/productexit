import { longDate } from '../../lib/format'
import { ApiKeySourceRow, StripeSourceRow } from './revenue-source'
import type { SourceKind, StudioProduct } from './schemas'

function providerName(kind: SourceKind): string {
  switch (kind) {
    case 'stripe':
      return 'Stripe'
    case 'paddle':
      return 'Paddle'
    case 'lemon_squeezy':
      return 'Lemon Squeezy'
    case 'dodo_payments':
      return 'Dodo Payments'
    case 'github':
      return 'GitHub'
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

function monthYear(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { month: 'long', year: 'numeric', timeZone: 'UTC' })
}

/**
 * The buyer's revenue card on a product they bought (F-19). The seller's
 * access is never handed over: the buyer connects their own account. A
 * provider the seller still uses for an earnout can't be connected until that
 * link ends.
 */
export function RevenueHandoverCard({ product }: { product: StudioProduct }) {
  const h = product.revenueHandover
  if (!h) return null
  const held = new Set(h.sellerFeedKinds)
  const heldNames = h.sellerFeedKinds.map(providerName).join(' and ')
  return (
    <section aria-labelledby="revenue-handover-title" className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 id="revenue-handover-title" className="text-xl font-bold tracking-tight">
        Revenue after the sale
      </h2>
      {h.connectPrompt && (
        <p role="note" className="mt-2 rounded-lg bg-brand-50 p-2.5 text-[15px] text-brand-800">
          Connect your own Stripe, Paddle, Lemon Squeezy or Dodo Payments account to keep this product’s revenue up to date. The seller’s access is never passed on to you.
        </p>
      )}
      {held.size > 0 && (
        <p className="mt-2 text-[15px] text-slate-600">
          The seller’s {heldNames} connection still imports for the earnout
          {h.earnoutLastMeasureOn ? ` until the last measurement on ${longDate(h.earnoutLastMeasureOn)}` : ''}. It ends
          automatically after that. Until then you can connect a different provider; your figures win for the months they cover.
        </p>
      )}
      <p className="mt-2 text-sm text-slate-500">
        Your account’s figures start in {monthYear(h.importFrom)}. Earlier months keep the seller’s history.
      </p>
      <ul className="mt-4 space-y-4">
        {!held.has('stripe') && <StripeSourceRow product={product} />}
        {!held.has('paddle') && <ApiKeySourceRow product={product} kind="paddle" />}
        {!held.has('lemon_squeezy') && <ApiKeySourceRow product={product} kind="lemon_squeezy" />}
        {!held.has('dodo_payments') && <ApiKeySourceRow product={product} kind="dodo_payments" />}
      </ul>
    </section>
  )
}
