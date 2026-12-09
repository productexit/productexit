import { useId } from 'react'
import { networkLabel, type SocialNetwork } from '../social/api'
import { useUpdateListing } from '../studio/api'
import type { StudioProduct } from '../studio/schemas'
import type { ListingPlan } from './schemas'

function planName(plan: ListingPlan): string {
  switch (plan) {
    case 'basic':
      return 'Basic'
    case 'plus':
      return 'Plus'
    case 'premium':
      return 'Premium'
    default: {
      const exhaustive: never = plan
      return exhaustive
    }
  }
}

/** "our Facebook Page and X account", naming only the networks in use. */
function wherePosted(networks: readonly SocialNetwork[]): string {
  const names = networks.map((n) => (n === 'x' ? 'X account' : networkLabel(n)))
  return 'our ' + (names.length > 1 ? names.slice(0, -1).join(', ') + ' and ' + names[names.length - 1] : names[0])
}

/**
 * The seller's choice to keep a listing off Product Exit's Facebook Page and X
 * account. Shown on the plan step and while the listing is live; opting out of
 * a live listing takes posts already made down.
 */
export function SocialOptOut({ product }: { product: StudioProduct }) {
  const update = useUpdateListing(product.id)
  const id = useId()
  const hintId = useId()
  const listing = product.listing
  // Nothing is offered while Product Exit won't post the listing anywhere:
  // posting off, no network configured, or a plan that isn't posted.
  const posting = listing?.socialPosting
  if (!listing || !posting || posting.networks.length === 0 || !product.contentEditable) return null
  const live = listing.status === 'published'
  const plans = listing.status === 'draft' && posting.plans.length > 0 ? posting.plans.map(planName) : []
  return (
    <div className="mt-5">
      <div className="flex items-start gap-3 text-[15px] leading-relaxed">
        <input
          id={id}
          type="checkbox"
          className="mt-1 size-4 accent-brand-600"
          checked={listing.socialAutopostOptOut}
          aria-describedby={hintId}
          // aria-disabled keeps focus on the box while the change saves.
          aria-disabled={update.isPending}
          onChange={(e) => {
            if (update.isPending) return
            update.mutate({ socialAutopostOptOut: e.target.checked })
          }}
        />
        <label htmlFor={id}>
          <span className="font-medium">Don't post this listing on Product Exit's social pages</span>
          <span id={hintId} className="mt-1 block text-slate-600">
            We share new{plans.length > 0 && ` ${plans.join(' and ')}`} listings on {wherePosted(posting.networks)}, using only
            what visitors without an NDA can see.
            {live && ' Ticking this takes down posts already made.'}
          </span>
        </label>
      </div>
      {update.error && <p role="alert" className="mt-2 text-sm text-red-700">{update.error.message}</p>}
    </div>
  )
}

/** The opt-out on a live listing's page. */
export function SocialPostsCard({ product }: { product: StudioProduct }) {
  if (product.listing?.status !== 'published' || !product.listing.socialPosting?.networks.length || !product.contentEditable) return null
  return (
    <section aria-labelledby="social-posts-heading" className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 id="social-posts-heading" className="text-xl font-bold tracking-tight">Social posts</h2>
      <SocialOptOut product={product} />
    </section>
  )
}
