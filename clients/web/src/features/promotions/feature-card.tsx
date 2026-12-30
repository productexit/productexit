import { useEffect, useRef } from 'react'
import { Link, useLocation } from 'react-router'
import { FormError } from '../../components/form'
import { longDate, promotionLastDay } from '../../lib/format'
import { formatMoney } from '../../lib/money'
import { useAuth } from '../auth/auth-context'
import { useCheckout } from '../billing/api'
import type { StudioProduct } from '../studio/schemas'
import { usePromotion } from './api'

/** For a published listing: what is featuring it now, and placements to buy. */
export function FeatureCard({ product }: { product: StudioProduct }) {
  const auth = useAuth()
  const promotion = usePromotion(product.id)
  const checkout = useCheckout()
  const data = promotion.data
  const heading = useRef<HTMLHeadingElement>(null)
  const linked = useLocation().hash === '#feature'
  const shown = product.listing?.status === 'published' && !!data

  // The weekly report links here. The card loads after the page, so the browser can't find the anchor itself.
  useEffect(() => {
    if (!linked || !shown) return
    heading.current?.scrollIntoView?.({ block: 'center' })
    heading.current?.focus({ preventScroll: true })
  }, [linked, shown])

  if (product.listing?.status !== 'published' || !data) return null
  const { boosts, featuredFrom, featuredUntil, homepageUntil, adminFeature } = data
  const isAdmin = auth.status === 'authenticated' && auth.user.platformRole === 'admin'

  return (
    <section id="feature" aria-labelledby="feature-heading" className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 id="feature-heading" ref={heading} tabIndex={-1} className="outline-none text-xl font-bold tracking-tight">Feature this listing</h2>
      <p className="mt-1 text-[15px] text-slate-600">
        Featured listings appear, labelled, in a strip above the marketplace and their category. The strip shows six at a time and takes turns.
      </p>
      {adminFeature && (
        <p role="status" className="mt-3 text-[15px] font-semibold text-brand-700">
          {`Featured by Product Exit${adminFeature.publicAt ? ` from ${longDate(adminFeature.publicAt)}` : ''}${
            adminFeature.endsAt ? ` until ${promotionLastDay(adminFeature.endsAt)}` : ' while this listing is live'
          }.`}{' '}
          No success fee applies to deals opened meanwhile.
        </p>
      )}
      {featuredUntil && (
        <p role="status" className="mt-3 text-[15px] font-semibold text-brand-700">
          {featuredFrom ? `Featured from ${longDate(featuredFrom)} to ${longDate(featuredUntil)}.` : `Featured until ${longDate(featuredUntil)}.`}
        </p>
      )}
      {homepageUntil && <p className="mt-2 text-[15px] text-slate-700">Your plan's homepage placement runs until {longDate(homepageUntil)}.</p>}
      {boosts.length === 0 && (
        <p className="mt-3 text-[15px] text-slate-700">
          Featured placements aren't on sale at the moment.
          {isAdmin && (
            <>
              {' '}A featured catalog entry needs a duration and a Stripe price:{' '}
              <Link to="/admin/billing/catalog" className="font-semibold text-brand-700 underline">set one up in the billing catalog</Link>.
            </>
          )}
        </p>
      )}
      {boosts.length > 0 && (
        <div className="mt-4 flex flex-col gap-2">
          {boosts.map((b) => (
            <button
              key={b.productKey}
              type="button"
              disabled={checkout.isPending || checkout.isSuccess}
              onClick={() => checkout.mutate({ productKey: b.productKey, productId: product.id, returnPath: `/studio/listings/${product.id}` })}
              className="flex cursor-pointer justify-between gap-3 rounded-lg bg-emerald-700 px-4 py-2.5 text-sm font-semibold text-white shadow-sm hover:bg-emerald-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700 disabled:cursor-not-allowed disabled:opacity-60"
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
