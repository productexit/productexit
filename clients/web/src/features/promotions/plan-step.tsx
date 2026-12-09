import { useId, useState } from 'react'
import { FormError } from '../../components/form'
import { formatMoney } from '../../lib/money'
import { useCheckout } from '../billing/api'
import { formatBps } from '../platform/api'
import { usePublish } from '../studio/api'
import type { StudioProduct } from '../studio/schemas'
import { usePromotion } from './api'
import { SocialOptOut } from './social-opt-out'
import type { ListingPlan, PlanOption } from './schemas'

function price(cents: number, currency: string): string {
  return formatMoney(cents, currency.toUpperCase(), 'en-US', { trimZeroFraction: true })
}

function benefits(o: PlanOption): string[] {
  const fee = `${formatBps(o.feeBps, 'en-US')} success fee when it sells`
  const priority = 'Listed ahead of basic listings published the same day'
  const digest = 'In the weekly digest'
  switch (o.plan) {
    case 'basic':
      return ['Your listing on the marketplace', fee]
    case 'plus':
      return ['Plus badge', priority, digest, 'Valuation report included', fee]
    case 'premium':
      return [
        'Premium badge',
        priority,
        digest,
        'Valuation report included',
        ...(o.homepageDays > 0 ? [`Featured on the homepage for ${o.homepageDays} days`] : []),
        ...(o.reviewCall ? ['A listing review call with our team'] : []),
        fee,
      ]
    default: {
      const exhaustive: never = o.plan
      return exhaustive
    }
  }
}

/**
 * The last step of publishing: pick a plan, then list. A plan that isn't paid
 * for goes to Checkout, and the confirmed payment publishes the listing.
 */
export function PlanStep({ product, left, onPublish }: { product: StudioProduct; left: number; onPublish?: () => void }) {
  const promotion = usePromotion(product.id)
  const publish = usePublish(product.id)
  const checkout = useCheckout()
  const name = useId()
  const [chosen, setChosen] = useState<ListingPlan | null>(null)

  const options = promotion.data?.plans.filter((p) => p.available) ?? []
  // Start on the best plan already paid for.
  const owned = options.findLast((p) => p.paid)?.plan ?? 'basic'
  const selected = options.find((p) => p.plan === (chosen ?? owned))
  const mustPay = selected !== undefined && !selected.paid
  const pending = publish.isPending || checkout.isPending || checkout.isSuccess

  function submit() {
    onPublish?.()
    if (mustPay) {
      checkout.mutate({ productKey: selected.productKey, productId: product.id, returnPath: `/studio/listings/${product.id}` })
    } else {
      publish.mutate(selected?.plan)
    }
  }

  return (
    <>
      {options.length > 1 && (
        <fieldset className="mt-6">
          <legend className="text-lg font-bold">Choose a plan</legend>
          <div className="mt-3 grid gap-3 md:grid-cols-3">
            {options.map((o) => (
              <label key={o.plan} className="flex cursor-pointer flex-col rounded-xl border border-slate-200 p-4 has-checked:border-brand-600 has-checked:bg-brand-50">
                <span className="flex items-center gap-2">
                  <input type="radio" name={name} value={o.plan} checked={selected?.plan === o.plan} onChange={() => setChosen(o.plan)} />
                  <span className="font-semibold">{o.name}</span>
                </span>
                <span className="mt-1 font-mono text-sm">
                  {o.plan === 'basic' ? 'Free' : o.paid ? 'Paid' : `${price(o.amountCents, o.currency)} once`}
                </span>
                <ul className="mt-2 list-disc space-y-1 pl-4 text-sm text-slate-600">
                  {benefits(o).map((b) => <li key={b}>{b}</li>)}
                </ul>
              </label>
            ))}
          </div>
          <p className="mt-2 text-sm text-slate-500">
            Plan payments aren't refunded after publishing, unless we remove the listing because of a fault on our side.
          </p>
        </fieldset>
      )}
      <SocialOptOut product={product} />
      <div className="mt-4"><FormError error={publish.error ?? checkout.error} /></div>
      <div className="mt-6 flex items-center justify-end gap-4">
        <p className="text-[15px] text-slate-600">{left === 0 ? 'Ready to go' : `${left} ${left === 1 ? 'item' : 'items'} left`}</p>
        <button
          type="button"
          disabled={left > 0 || pending || product.stage === 'building'}
          onClick={submit}
          className="rounded-xl bg-ink px-6 py-3 text-[17px] font-semibold text-white hover:bg-ink-soft disabled:bg-slate-200 disabled:text-slate-500"
        >
          {pending ? 'Listing…' : mustPay ? `Pay ${price(selected.amountCents, selected.currency)} and list` : 'List for sale'}
        </button>
      </div>
    </>
  )
}
