import { FormError } from '../../components/form'
import { longDateTime } from '../../lib/format'
import { useNow } from '../../lib/use-now'
import type { StudioProduct } from '../studio/schemas'
import { useCopyShareLink, useShowToEveryone } from './api'

/** For a live listing still in early access: share it, or open it to everyone. */
export function EarlyAccessCard({ product }: { product: StudioProduct }) {
  const now = useNow()
  const show = useShowToEveryone(product.id)
  const share = useCopyShareLink(product.id)
  const listing = product.listing
  if (!listing || (listing.status !== 'published' && listing.status !== 'under_offer')) return null
  if (listing.publicAt === null || new Date(listing.publicAt).getTime() <= new Date(now).getTime()) return null

  return (
    <section aria-labelledby="early-access-heading" className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 id="early-access-heading" className="text-xl font-bold tracking-tight">Early access</h2>
      <p className="mt-1 text-[15px] text-slate-600">
        Pro buyers see your listing first. It opens to everyone on {longDateTime(listing.publicAt)}.
      </p>
      <div className="mt-4 flex flex-wrap gap-3">
        <button type="button" onClick={() => show.mutate()} disabled={show.isPending}
          className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
          Show to everyone now
        </button>
        <button type="button" onClick={() => share.mutate()} disabled={share.isPending}
          className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold hover:border-slate-400 disabled:opacity-60">
          Copy share link
        </button>
      </div>
      {share.data && (
        <label className="mt-3 block text-sm font-medium text-slate-700">
          Anyone with this link can open the listing
          <input readOnly value={share.data} onFocus={(e) => e.target.select()}
            className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 font-mono text-xs" />
        </label>
      )}
      <div className="mt-2"><FormError error={show.error ?? share.error} /></div>
    </section>
  )
}
