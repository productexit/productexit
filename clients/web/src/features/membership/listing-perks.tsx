import { Link } from 'react-router'
import { FormError } from '../../components/form'
import { longDateTime } from '../../lib/format'
import type { ListingDetail } from '../listing/schemas'
import { useExportMetrics } from './api'

/** Shown while a listing is visible to Pro buyers only. */
export function EarlyAccessNotice({ listing }: { listing: ListingDetail }) {
  if (listing.earlyAccessUntil === null) return null
  return (
    <p className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-[15px] text-amber-900">
      <span className="font-semibold">Early access.</span> This listing opens to everyone on {longDateTime(listing.earlyAccessUntil)}.
      Until then it's shown to Pro buyers and people the seller shares it with.
    </p>
  )
}

/** CSV export for Pro buyers and the seller; others are told it's part of Pro. */
export function MetricsExport({ listing }: { listing: ListingDetail }) {
  const download = useExportMetrics(listing.id)
  if (!listing.proViewer && !listing.viewer?.isSeller) {
    return (
      <p className="mt-4 text-sm text-slate-500">
        <Link to="/pricing" className="font-semibold text-brand-700 hover:underline">Pro buyers</Link> get the full history and a CSV export.
      </p>
    )
  }
  return (
    <div className="mt-4 space-y-2">
      <button
        type="button"
        onClick={() => download.mutate()}
        disabled={download.isPending}
        className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold hover:border-slate-400 disabled:opacity-60"
      >
        {download.isPending ? 'Preparing…' : 'Export CSV'}
      </button>
      <FormError error={download.error} />
    </div>
  )
}
