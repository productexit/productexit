import { useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import {
  flagReasonLabel,
  useAdminListing,
  useListingModeration,
  useResolveFlag,
  type AdminListingDetail,
  type ListingFlag,
} from '../../features/admin/listings-api'
import { PromotionSection } from './listing-promotion'
import { listingStatusLabel, listingStatusTone } from '../../features/studio/labels'
import { activityTime, longDate, money } from '../../lib/format'

const textareaClass =
  'mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

/** One listing as staff see it: stored fields, flags, history, and the controls. */
export function AdminListingPage() {
  const { listingId = '' } = useParams()
  const query = useAdminListing(listingId)
  return (
    <div>
      <p><Link to="/admin/listings" className="text-sm font-semibold text-brand-700 hover:text-brand-900">← Listings</Link></p>
      {query.isPending ? (
        <p className="mt-4 text-slate-500 animate-loading">Loading listing…</p>
      ) : query.isLoadingError ? (
        <p role="alert" className="mt-4 text-red-700">{query.error.message}</p>
      ) : (
        <Detail l={query.data} />
      )}
    </div>
  )
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6">
      <h3 className="text-xl font-bold">{title}</h3>
      <div className="mt-3">{children}</div>
    </section>
  )
}

function Detail({ l }: { l: AdminListingDetail }) {
  return (
    <div className="mt-3 space-y-6">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">
          {l.name}
          <span className={`ml-3 rounded-full px-3 py-1 align-middle text-sm font-semibold ${listingStatusTone(l.status)}`}>
            {listingStatusLabel(l.status)}
          </span>
        </h2>
        <p className="text-slate-600">{l.tagline}</p>
        <p className="mt-1 text-sm text-slate-500">
          Seller <Link to={`/admin/users/${l.sellerId}`} className="font-semibold text-brand-700">{l.sellerName}</Link> · joined {longDate(l.sellerCreatedAt)} ·{' '}
          {money(l.askingPriceCents, l.currency)} {l.listingType === 'auction' ? 'starting bid' : 'asking'}
          {l.mrrCents !== null && ` · ${money(l.mrrCents, l.currency)} MRR`}
        </p>
      </header>

      {l.removalReason && l.status === 'removed' && (
        <div className="rounded-2xl border border-red-200 bg-red-50 p-5 text-red-900">
          <p className="font-semibold">Removed {l.removedAt ? longDate(l.removedAt) : ''}</p>
          <p className="mt-1 whitespace-pre-wrap">{l.removalReason}</p>
        </div>
      )}
      {l.reviewNote && l.status === 'draft' && (
        <div className="rounded-2xl border border-amber-200 bg-amber-50 p-5 text-amber-900">
          <p className="font-semibold">Changes requested</p>
          <p className="mt-1 whitespace-pre-wrap">{l.reviewNote}</p>
        </div>
      )}

      <Actions l={l} />
      <PromotionSection l={l} />

      <Section title={`Flags (${l.flags.filter((f) => f.status === 'open').length} open)`}>
        {l.flags.length === 0 ? <p className="text-slate-600">No reports or automated flags.</p> : (
          <ul className="divide-y divide-slate-100">
            {l.flags.map((f) => <FlagRow key={f.id} flag={f} canAct={l.canAct} />)}
          </ul>
        )}
      </Section>

      <Section title="Listing as stored">
        <dl className="grid gap-x-6 gap-y-2 text-[15px] sm:grid-cols-2">
          <div><dt className="text-slate-500">Category</dt><dd>{l.category}</dd></div>
          <div><dt className="text-slate-500">Website</dt><dd>{l.websiteUrl || 'None'}</dd></div>
          <div className="sm:col-span-2"><dt className="text-slate-500">Description</dt><dd className="whitespace-pre-wrap">{l.description || 'None'}</dd></div>
          <div className="sm:col-span-2"><dt className="text-slate-500">Reason for sale</dt><dd className="whitespace-pre-wrap">{l.saleReason || 'None'}</dd></div>
          <div><dt className="text-slate-500">Verified</dt><dd>{l.verifications.length ? l.verifications.join(', ') : 'Nothing verified'}</dd></div>
        </dl>
      </Section>

      <div className="grid gap-6 lg:grid-cols-2">
        <Section title={`Offers (${l.offers.length})`}>
          {l.offers.length === 0 ? <p className="text-slate-600">None.</p> : (
            <ul className="space-y-1 text-[15px]">
              {l.offers.map((o) => (
                <li key={o.id}>{o.buyerName}: <span className="font-mono">{money(o.amountCents, l.currency)}</span> · {o.status} · {activityTime(o.createdAt)}</li>
              ))}
            </ul>
          )}
        </Section>
        <Section title={`Deals (${l.deals.length})`}>
          {l.deals.length === 0 ? <p className="text-slate-600">None.</p> : (
            <ul className="space-y-1 text-[15px]">
              {l.deals.map((d) => (
                <li key={d.id}>#{d.reference} · {d.buyerName} · <span className="font-mono">{money(d.amountCents, l.currency)}</span> · {d.status}</li>
              ))}
            </ul>
          )}
        </Section>
      </div>

      <Section title={`NDA signatures (${l.signatures.length})`}>
        {l.signatures.length === 0 ? <p className="text-slate-600">None.</p> : (
          <ul className="space-y-1 text-[15px]">
            {l.signatures.map((s) => <li key={s.id}>{s.signerName} · {s.status} · {activityTime(s.signedAt)}</li>)}
          </ul>
        )}
      </Section>

      <Section title="History">
        {l.canAct && (
          <p className="mb-3">
            <Link to={`/admin/audit?entity=listing&entityId=${l.id}`} className="text-sm font-semibold text-brand-700 hover:text-brand-900">
              Search the audit log
            </Link>
          </p>
        )}
        {l.history.length === 0 ? <p className="text-slate-600">No recorded changes.</p> : (
          <ul className="space-y-1 text-[15px]">
            {l.history.map((h, i) => (
              <li key={i}><span className="font-mono text-sm">{h.action}</span> · {h.actorName} · {activityTime(h.createdAt)}</li>
            ))}
          </ul>
        )}
      </Section>
    </div>
  )
}

function FlagRow({ flag, canAct }: { flag: ListingFlag; canAct: boolean }) {
  const resolve = useResolveFlag()
  return (
    <li className="py-3">
      <p className="font-semibold">
        {flagReasonLabel(flag.reason)}
        <span className="ml-2 text-sm font-normal text-slate-500">
          {flag.source === 'system' ? 'automated' : `reported by ${flag.reporterName}`} · {activityTime(flag.createdAt)}
        </span>
      </p>
      {flag.detail && <p className="text-[15px] text-slate-700">{flag.detail}</p>}
      {flag.status === 'open' ? (
        canAct && (
          <div className="mt-2 flex gap-2">
            <button type="button" disabled={resolve.isPending} onClick={() => resolve.mutate({ flagId: flag.id, status: 'dismissed', note: '' })} className="rounded-lg border border-slate-300 px-3 py-1 text-sm font-semibold hover:bg-slate-50">Dismiss</button>
            <button type="button" disabled={resolve.isPending} onClick={() => resolve.mutate({ flagId: flag.id, status: 'actioned', note: '' })} className="rounded-lg border border-slate-300 px-3 py-1 text-sm font-semibold hover:bg-slate-50">Mark actioned</button>
          </div>
        )
      ) : (
        <p className="text-sm text-slate-500">{flag.status === 'dismissed' ? 'Dismissed' : 'Actioned'} {flag.resolvedAt ? activityTime(flag.resolvedAt) : ''}</p>
      )}
      <FormError error={resolve.error} />
    </li>
  )
}

function Actions({ l }: { l: AdminListingDetail }) {
  const mod = useListingModeration(l.id)
  const [dialog, setDialog] = useState<'remove' | 'changes' | null>(null)
  if (!l.canAct) {
    return <p className="rounded-xl bg-slate-100 px-4 py-3 text-[15px] text-slate-600">Support can read listings but only admins can act on them.</p>
  }
  const removable = ['draft', 'pending_review', 'published', 'under_offer', 'ended'].includes(l.status)
  return (
    <Section title="Actions">
      <div className="flex flex-wrap gap-3">
        {l.status === 'pending_review' && (
          <>
            <button type="button" disabled={mod.approve.isPending} onClick={() => mod.approve.mutate(l.submittedAt)} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">Approve and publish</button>
            <button type="button" onClick={() => setDialog('changes')} className="press rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">Request changes…</button>
          </>
        )}
        {l.status === 'removed' && (
          <button type="button" disabled={mod.restore.isPending} onClick={() => mod.restore.mutate()} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">Restore to draft</button>
        )}
        {removable && (
          <button type="button" onClick={() => setDialog('remove')} className="press rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800">Remove from marketplace…</button>
        )}
        {!removable && l.status !== 'removed' && l.status !== 'pending_review' && <p className="text-slate-600">Nothing to do for a {l.status} listing.</p>}
      </div>
      <FormError error={mod.approve.error ?? mod.restore.error} />
      {dialog === 'remove' && <RemoveDialog l={l} onClose={() => setDialog(null)} />}
      {dialog === 'changes' && <ChangesDialog l={l} onClose={() => setDialog(null)} />}
    </Section>
  )
}

function RemoveDialog({ l, onClose }: { l: AdminListingDetail; onClose: () => void }) {
  const mod = useListingModeration(l.id)
  const [reason, setReason] = useState('')
  const [notify, setNotify] = useState(true)
  const [force, setForce] = useState(false)
  const [platformFault, setPlatformFault] = useState(false)
  const needsForce = l.status === 'under_offer'

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    mod.remove.mutate({ reason: reason.trim(), notifySeller: notify, force, platformFault }, { onSuccess: onClose })
  }

  return (
    <Dialog title={`Remove ${l.name}`} onClose={onClose}>
      <form onSubmit={onSubmit} className="space-y-4">
        <label className="block text-sm font-medium text-slate-700">
          Reason
          <textarea value={reason} onChange={(e) => setReason(e.target.value)} rows={4} maxLength={2000} required className={textareaClass} />
        </label>
        <label className="flex items-center gap-2 text-[15px]">
          <input type="checkbox" checked={notify} onChange={(e) => setNotify(e.target.checked)} /> Email the seller the reason
        </label>
        <label className="flex items-start gap-2 text-[15px]">
          <input type="checkbox" className="mt-1" checked={platformFault} onChange={(e) => setPlatformFault(e.target.checked)} />
          This is our fault. Flag any paid listing plan for a refund.
        </label>
        {needsForce && (
          <label className="flex items-start gap-2 text-[15px] text-red-900">
            <input type="checkbox" className="mt-1" checked={force} onChange={(e) => setForce(e.target.checked)} />
            This listing is under offer. Removing it cancels a deal that is still waiting for signatures.
          </label>
        )}
        <p className="text-sm text-slate-500">Pending offers are declined and their buyers emailed. The listing disappears from the marketplace at once.</p>
        <FormError error={mod.remove.error} />
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
          <button type="submit" disabled={mod.remove.isPending || reason.trim() === '' || (needsForce && !force)} className="press rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800 disabled:opacity-60">
            {mod.remove.isPending ? 'Removing…' : 'Remove listing'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}

function ChangesDialog({ l, onClose }: { l: AdminListingDetail; onClose: () => void }) {
  const mod = useListingModeration(l.id)
  const [note, setNote] = useState('')
  return (
    <Dialog title="Request changes" onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          mod.requestChanges.mutate(note.trim(), { onSuccess: onClose })
        }}
        className="space-y-4"
      >
        <label className="block text-sm font-medium text-slate-700">
          What should the seller change? (emailed to them)
          <textarea value={note} onChange={(e) => setNote(e.target.value)} rows={5} maxLength={2000} required className={textareaClass} />
        </label>
        <FormError error={mod.requestChanges.error} />
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
          <button type="submit" disabled={mod.requestChanges.isPending || note.trim() === ''} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
            Send back to draft
          </button>
        </div>
      </form>
    </Dialog>
  )
}
