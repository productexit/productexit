import { FormError } from '../../components/form'
import { longDate } from '../../lib/format'
import { formatMoney } from '../../lib/money'
import { useCheckout } from '../billing/api'
import type { StudioProduct } from '../studio/schemas'
import { usePromotion } from './api'

/** For a published listing: what is featuring it now, and placements to buy. */
export function BoostCard({ product }: { product: StudioProduct }) {
  const promotion = usePromotion(product.id)
  const checkout = useCheckout()
  const data = promotion.data
  if (product.listing?.status !== 'published' || !data) return null
  const { boosts, featuredFrom, featuredUntil, homepageUntil } = data
  if (boosts.length === 0 && !featuredUntil && !homepageUntil) return null

  return (
    <section aria-labelledby="boost-heading" className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 id="boost-heading" className="text-xl font-bold tracking-tight">Feature this listing</h2>
      <p className="mt-1 text-[15px] text-slate-600">
        Featured listings appear, labelled, in a strip above the marketplace and their category. The strip shows six at a time and takes turns.
      </p>
      {featuredUntil && (
        <p role="status" className="mt-3 text-[15px] font-semibold text-brand-700">
          {featuredFrom ? `Featured from ${longDate(featuredFrom)} to ${longDate(featuredUntil)}.` : `Featured until ${longDate(featuredUntil)}.`}
        </p>
      )}
      {homepageUntil && <p className="mt-2 text-[15px] text-slate-700">Your plan's homepage placement runs until {longDate(homepageUntil)}.</p>}
      {boosts.length > 0 && (
        <div className="mt-4 flex flex-col gap-2">
          {boosts.map((b) => (
            <button
              key={b.productKey}
              type="button"
              disabled={checkout.isPending || checkout.isSuccess}
              onClick={() => checkout.mutate({ productKey: b.productKey, productId: product.id, returnPath: `/studio/listings/${product.id}` })}
              className="flex justify-between gap-3 rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold hover:border-slate-400 disabled:opacity-60"
            >
              <span>{featuredUntil ? `Add ${b.days} days` : `Feature for ${b.days} days`}</span>
              <span className="font-mono">{formatMoney(b.amountCents, b.currency.toUpperCase(), 'en-US', { trimZeroFraction: true })}</span>
            </button>
          ))}
        </div>
      )}
      <div className="mt-2"><FormError error={checkout.error} /></div>
    </section>
  )
}
