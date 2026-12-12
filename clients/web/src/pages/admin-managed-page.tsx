import { useParams } from 'react-router'
import { FormError } from '../components/form'
import { useBrokerView } from '../features/addons/api'
import { longDateTime, money } from '../lib/format'

/** The broker's view of a managed listing: the seller's Studio and the buyer inquiries. Every view is logged. */
export function AdminManagedPage() {
  const { listingId = '' } = useParams()
  const view = useBrokerView(listingId)
  if (view.isPending) return <p className="text-slate-600">Loading…</p>
  if (view.error) return <FormError error={view.error} />
  return (
    <div className="space-y-6">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">Managed listing inquiries</h2>
        <p className="mt-1 text-sm text-slate-600">{view.data.inquiries.length} conversations. This view is logged.</p>
      </header>
      <section className="rounded-xl border border-slate-200 p-4 text-sm">
        <h3 className="font-semibold">{view.data.studio.name}</h3>
        <p className="text-slate-600">{view.data.studio.tagline}</p>
        <dl className="mt-3 grid grid-cols-2 gap-x-6 gap-y-1 sm:grid-cols-3">
          <dt className="text-slate-500">Seller</dt>
          <dd>{view.data.listing.sellerName}</dd>
          <dt className="text-slate-500">Stage</dt>
          <dd>{view.data.studio.stage}</dd>
          <dt className="text-slate-500">Listing status</dt>
          <dd>{view.data.listing.status}</dd>
          <dt className="text-slate-500">Asking price</dt>
          <dd>{money(view.data.listing.askingPriceCents, view.data.listing.currency)}</dd>
          <dt className="text-slate-500">MRR</dt>
          <dd>{view.data.studio.mrrCents === null ? 'Not stated' : money(view.data.studio.mrrCents, view.data.listing.currency)}</dd>
          <dt className="text-slate-500">Readiness</dt>
          <dd>
            {view.data.studio.readiness.filter((r) => r.done && !r.optional).length} of{' '}
            {view.data.studio.readiness.filter((r) => !r.optional).length} required steps done
          </dd>
        </dl>
      </section>
      {view.data.inquiries.map((c) => (
        <section key={c.conversationId} className="rounded-xl border border-slate-200 p-4">
          <h3 className="font-semibold">{c.buyerName} <span className="font-normal text-slate-500">· {longDateTime(c.lastMessageAt)}</span></h3>
          <ol className="mt-3 space-y-2 text-sm">
            {c.messages.map((m, i) => (
              <li key={i}>
                <span className="font-medium">{m.senderName}:</span> <span className="whitespace-pre-wrap">{m.body}</span>
              </li>
            ))}
          </ol>
        </section>
      ))}
    </div>
  )
}
