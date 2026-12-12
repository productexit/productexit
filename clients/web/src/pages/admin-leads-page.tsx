import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { FormError, SubmitButton } from '../components/form'
import { useManagedLeads, useManagedTerms, useSetLeadStatus, type ManagedLead } from '../features/addons/api'
import { longDate, money } from '../lib/format'

const statuses: ManagedLead['status'][] = ['new', 'contacted', 'won', 'closed']

/** Admin → Managed sales: enquiries from sellers, and each listing's fee and broker. */
export function AdminLeadsPage() {
  const [status, setStatus] = useState('')
  const leads = useManagedLeads(status)
  const setStatusMutation = useSetLeadStatus()
  return (
    <div className="space-y-10">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">Managed sale inquiries</h2>
        <p className="mt-1 text-sm text-slate-600">Enquiries from sellers above the threshold. Set the agreed fee and broker on the listing.</p>
      </header>
      <section aria-labelledby="leads-heading" className="space-y-4">
        <div className="flex items-center justify-between gap-3">
          <h3 id="leads-heading" className="text-lg font-bold">Enquiries</h3>
          <select aria-label="Filter by status" value={status} onChange={(e) => setStatus(e.target.value)} className="rounded-md border border-slate-300 px-2 py-1 text-sm">
            <option value="">All</option>
            {statuses.map((s) => (
              <option key={s} value={s}>{s}</option>
            ))}
          </select>
        </div>
        {leads.isPending && <p className="text-slate-600">Loading…</p>}
        {leads.error && <FormError error={leads.error} />}
        <ul className="space-y-3">
          {leads.data?.items.map((l) => (
            <li key={l.id} className="rounded-xl border border-slate-200 p-4 text-sm">
              <p className="font-semibold">
                {l.productName || 'Listing'} · asking {l.currency ? money(l.askingPriceCents, l.currency) : `${(l.askingPriceCents / 100).toLocaleString('en-US')} (currency unknown)`}
              </p>
              <p className="text-slate-600">
                {l.sellerName} ({l.sellerEmail}) · {longDate(l.createdAt)}
              </p>
              {l.message && <p className="mt-2 whitespace-pre-wrap text-slate-700">{l.message}</p>}
              <div className="mt-3 flex flex-wrap items-center gap-3">
                <label className="text-sm">
                  Status{' '}
                  <select
                    value={l.status}
                    onChange={(e) => setStatusMutation.mutate({ id: l.id, status: e.target.value as ManagedLead['status'] })}
                    className="rounded-md border border-slate-300 px-2 py-1"
                  >
                    {statuses.map((s) => (
                      <option key={s} value={s}>{s}</option>
                    ))}
                  </select>
                </label>
                {l.listingId && (
                  <Link to={`/admin/listings/${l.listingId}`} className="font-semibold text-brand-700">Open listing</Link>
                )}
              </div>
            </li>
          ))}
        </ul>
        <FormError error={setStatusMutation.error} />
      </section>
      <TermsForm />
    </div>
  )
}

function TermsForm() {
  const terms = useManagedTerms()
  const [listingId, setListingId] = useState('')
  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const fee = String(form.get('feeBps')).trim()
    const broker = String(form.get('brokerId')).trim()
    terms.mutate({
      listingId: String(form.get('listingId')).trim(),
      feeBps: fee === '' ? null : Number(fee),
      brokerId: broker === '' ? null : broker,
    })
    setListingId(String(form.get('listingId')).trim())
  }
  return (
    <section aria-labelledby="terms-heading" className="space-y-4 rounded-xl border border-slate-200 p-5">
      <h3 id="terms-heading" className="text-lg font-bold">Fee and broker</h3>
      <p className="text-sm text-slate-600">
        Fee in basis points (350 is 3.5%). Leave it blank to use the plan's fee. The broker is a staff member who can read this listing's inquiries. Every view is logged.
      </p>
      <form onSubmit={onSubmit} className="grid gap-3 sm:grid-cols-3">
        <label className="text-sm font-medium text-slate-700">
          Listing id
          <input name="listingId" required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
        </label>
        <label className="text-sm font-medium text-slate-700">
          Fee (bps)
          <input name="feeBps" type="number" min={0} max={1000} className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
        </label>
        <label className="text-sm font-medium text-slate-700">
          Broker user id
          <input name="brokerId" className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
        </label>
        <div className="sm:col-span-3">
          <SubmitButton pending={terms.isPending}>Save terms</SubmitButton>
        </div>
      </form>
      {terms.isSuccess && (
        <p role="status" className="text-sm text-green-800">
          Saved. <Link to={`/admin/managed/${listingId}`} className="font-semibold">View as broker</Link>
        </p>
      )}
      <FormError error={terms.error} />
    </section>
  )
}
