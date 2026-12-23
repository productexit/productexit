import { useState, type FormEvent } from 'react'
import { FormError, SubmitButton } from '../components/form'
import { useAssignServiceRequest, useCancelServiceRequest, useDeliverReview, useServiceRequests, type ServiceRequest } from '../features/addons/api'
import { useIsAdmin } from '../features/auth/use-is-admin'
import { longDate } from '../lib/format'

const filters = ['requested', 'in_progress', 'delivered', ''] as const

/** Admin → Reviews: assisted due-diligence requests. Assign, cancel, and deliver. */
export function AdminReviewsPage() {
  const [status, setStatus] = useState<(typeof filters)[number]>('requested')
  const requests = useServiceRequests(status)
  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-3xl font-bold tracking-tight">Assisted due diligence</h2>
        <select aria-label="Filter by status" value={status} onChange={(e) => setStatus(e.target.value as (typeof filters)[number])} className="rounded-md border border-slate-300 px-2 py-1 text-sm">
          {filters.map((f) => (
            <option key={f || 'all'} value={f}>{f || 'All'}</option>
          ))}
        </select>
      </header>
      {requests.isPending && <p className="text-slate-600">Loading…</p>}
      {requests.error && <FormError error={requests.error} />}
      <ul className="space-y-4">
        {requests.data?.items.map((r) => (
          <ReviewRow key={r.id} request={r} />
        ))}
      </ul>
      {requests.data?.items.length === 0 && <p className="text-sm text-slate-600">Nothing here.</p>}
    </div>
  )
}

function ReviewRow({ request: r }: { request: ServiceRequest }) {
  const assign = useAssignServiceRequest()
  const deliver = useDeliverReview()
  const cancel = useCancelServiceRequest()
  const isAdmin = useIsAdmin()
  const [file, setFile] = useState<File | null>(null)

  function onAssign(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    assign.mutate({ requestId: r.id, assigneeId: String(new FormData(e.currentTarget).get('assigneeId')).trim() })
  }

  return (
    <li className="space-y-3 rounded-xl border border-slate-200 p-4 text-sm">
      <p className="font-semibold">
        SLB-{r.dealNumber} · {r.buyerName} · {r.status.replace('_', ' ')}
      </p>
      <p className="text-slate-600">
        Requested {longDate(r.createdAt)}
        {r.sellerConsentedAt ? ' · seller has allowed access' : ' · waiting for the seller to allow access'}
        {r.assigneeName && ` · reviewer ${r.assigneeName}`}
      </p>
      {r.notes && <p className="whitespace-pre-wrap rounded bg-slate-50 p-3 text-slate-700">{r.notes}</p>}
      {isAdmin && r.status === 'requested' && (
        <form onSubmit={onAssign} className="flex flex-wrap items-end gap-3">
          <label className="text-sm font-medium text-slate-700">
            Reviewer's user id (staff)
            <input name="assigneeId" required className="mt-1 block rounded-md border border-slate-300 px-3 py-2" />
          </label>
          <SubmitButton pending={assign.isPending}>Assign</SubmitButton>
        </form>
      )}
      {r.status === 'in_progress' && (
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (file) deliver.mutate({ requestId: r.id, file })
          }}
          className="flex flex-wrap items-end gap-3"
        >
          <label className="text-sm font-medium text-slate-700">
            Report (PDF, PNG or JPEG)
            <input type="file" accept="application/pdf,image/png,image/jpeg" onChange={(e) => setFile(e.target.files?.[0] ?? null)} className="mt-1 block text-sm" />
          </label>
          <SubmitButton pending={deliver.isPending}>Deliver</SubmitButton>
        </form>
      )}
      {isAdmin && (r.status === 'requested' || r.status === 'in_progress') && (
        <button
          type="button"
          disabled={cancel.isPending}
          onClick={() => {
            const purchase = r.status === 'requested' ? 'The buyer can use their purchase again.' : 'It has started, so it uses up the buyer’s purchase.'
            if (window.confirm(`Cancel this review for ${r.buyerName}? ${purchase}`)) cancel.mutate(r.id)
          }}
          className="font-semibold text-red-700 hover:underline disabled:opacity-60"
        >
          {cancel.isPending ? 'Cancelling…' : 'Cancel the review'}
        </button>
      )}
      <FormError error={cancel.error} />
      <FormError error={assign.error} />
      <FormError error={deliver.error} />
    </li>
  )
}
