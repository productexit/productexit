import { money } from '../../lib/format'
import { useUpdateListing } from '../studio/api'
import type { StudioProduct } from '../studio/schemas'
import { tierForPrice, tierLabel } from './labels'

const editableStatus = new Set(['draft', 'withdrawn'])

/** Seller toggles for who can sign, offer, or bid. The proof tier follows the asking price. */
export function BuyerRequirementsCard({ product }: { product: StudioProduct }) {
  const update = useUpdateListing(product.id)
  const listing = product.listing
  const editable = !listing || editableStatus.has(listing.status)
  const identity = listing?.requireVerifiedIdentity ?? false
  const proof = listing?.requireProofOfFunds ?? false
  const price = listing?.askingPriceCents ?? product.suggestedPriceCents
  const tier = tierLabel(listing?.proofTier || tierForPrice(price))

  function save(patch: { requireVerifiedIdentity?: boolean; requireProofOfFunds?: boolean }) {
    update.mutate(patch)
  }

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-5">
      <h2 className="text-xl font-bold tracking-tight">Buyer requirements</h2>
      <p className="mt-1 text-[15px] text-slate-600">
        Buyers must meet these before they can sign an NDA, make an offer, or bid.
      </p>
      <div className="mt-4 space-y-3">
        <label className="flex items-start gap-3 text-[15px]">
          <input
            type="checkbox"
            className="mt-1"
            checked={identity}
            disabled={!editable || update.isPending}
            onChange={(e) => save({ requireVerifiedIdentity: e.target.checked })}
          />
          <span>Verified identity</span>
        </label>
        <label className="flex items-start gap-3 text-[15px]">
          <input
            type="checkbox"
            className="mt-1"
            checked={proof}
            disabled={!editable || update.isPending}
            onChange={(e) => save({ requireProofOfFunds: e.target.checked })}
          />
          <span>
            Proof of funds at {tier} or above
            <span className="mt-0.5 block text-sm text-slate-500">
              Covers the {money(price, listing?.currency ?? 'USD')} asking price. A higher tier also qualifies.
              {listing && listing.currency !== 'USD' && ' Tiers are in US dollars, so the price is converted at the current exchange rate.'}
            </span>
          </span>
        </label>
      </div>
      {!editable && (
        <p className="mt-3 text-sm text-slate-500">{listing?.status === 'pending_review'
            ? 'These are locked while the listing is in review. Withdraw it from review to change them.'
            : 'These stay as they were when the listing went live.'}</p>
      )}
      {update.isError && <p role="alert" className="mt-3 text-sm text-red-700">{update.error.message}</p>}
    </section>
  )
}
