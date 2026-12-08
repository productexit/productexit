import { useState, type ChangeEvent } from 'react'
import { FormError } from '../components/form'
import { useReferralSummary, useUploadTaxForm, type Reward } from '../features/account/api'
import { ApiError } from '../lib/api'
import { longDate, money } from '../lib/format'

const statusLabel: Record<Reward['status'], string> = {
  pending: 'Held until the refund window passes',
  approved: 'Approved, awaiting payout',
  paid: 'Paid',
  void: 'Cancelled',
}

/** Account → Referrals: your link, what it brought in, and what you're owed. */
export function AccountReferralsPage() {
  const summary = useReferralSummary()
  const upload = useUploadTaxForm()
  const [copied, setCopied] = useState(false)

  if (summary.isPending) return <Shell><p className="text-slate-600">Loading…</p></Shell>
  if (summary.error) return <Shell><FormError error={summary.error} /></Shell>
  const s = summary.data

  function copy() {
    void navigator.clipboard?.writeText(s.link)
    setCopied(true)
  }

  function onFile(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    if (file) upload.mutate(file)
  }

  return (
    <Shell>
      <section aria-labelledby="link-heading" className="space-y-3">
        <h2 id="link-heading" className="text-xl font-bold">Your link</h2>
        <p className="text-sm text-slate-600">
          Share it with sellers you know. When a seller you referred completes a sale, you earn a share of our success fee. It counts when they create their account after opening your link, in the same browser tab.
        </p>
        <div className="flex flex-wrap items-center gap-3">
          <code className="break-all rounded-lg bg-slate-100 px-3 py-2 text-sm">{s.link}</code>
          <button type="button" onClick={copy} className="rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold hover:bg-slate-50">
            {copied ? 'Copied' : 'Copy link'}
          </button>
        </div>
      </section>

      <dl className="mt-8 grid grid-cols-3 gap-4 text-center">
        <Count label="Signups" value={s.signups} />
        <Count label="Listings" value={s.listingsReferred} />
        <Count label="Closed deals" value={s.closedDeals} />
      </dl>

      <section aria-labelledby="rewards-heading" className="mt-10 space-y-4">
        <h2 id="rewards-heading" className="text-xl font-bold">Rewards</h2>
        <dl className="grid grid-cols-3 gap-4 text-sm">
          <Total label="Held" cents={s.pendingCents} />
          <Total label="Approved" cents={s.approvedCents} />
          <Total label="Paid" cents={s.paidCents} />
        </dl>
        {s.rewards.length === 0 ? (
          <p className="text-sm text-slate-600">No rewards yet. They appear here when a referred seller completes a sale.</p>
        ) : (
          <table className="w-full text-sm">
            <thead className="text-left text-slate-500">
              <tr>
                <th className="py-2 font-medium">Deal</th>
                <th className="py-2 font-medium">Amount</th>
                <th className="py-2 font-medium">Status</th>
              </tr>
            </thead>
            <tbody>
              {s.rewards.map((r) => (
                <tr key={r.id} className="border-t border-slate-200">
                  <td className="py-2">SLB-{r.dealNumber}</td>
                  <td className="py-2">{money(r.amountCents, r.currency)}</td>
                  <td className="py-2">
                    {statusLabel[r.status]}
                    {r.status === 'paid' && r.paidAt && <span className="text-slate-500"> on {longDate(r.paidAt)}</span>}
                    {r.payoutReference && <span className="text-slate-500"> · ref {r.payoutReference}</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>

      <section aria-labelledby="w9-heading" className="mt-10 space-y-3 rounded-xl border border-slate-200 p-5">
        <h2 id="w9-heading" className="text-lg font-bold">Tax form</h2>
        <p className="text-sm text-slate-600">
          We pay out by bank transfer or PayPal. Once your payouts in a calendar year pass ${(s.w9ThresholdCents / 100).toLocaleString()},
          we need a W-9 from you first. Only Product Exit admins can see the file.
        </p>
        <p className="text-sm text-slate-700">{s.taxFormOnFile ? 'A W-9 is on file.' : 'No W-9 on file yet.'}</p>
        <label className="block text-sm font-medium text-slate-700">
          Upload a PDF, PNG or JPEG (2 MB at most)
          <input type="file" accept="application/pdf,image/png,image/jpeg" onChange={onFile} disabled={upload.isPending} className="mt-2 block text-sm" />
        </label>
        {upload.isSuccess && <p role="status" className="text-sm text-green-800">Uploaded.</p>}
        {upload.error instanceof ApiError && upload.error.code !== 'MFA_STEP_UP_REQUIRED' && <FormError error={upload.error} />}
      </section>
    </Shell>
  )
}

function Shell({ children }: { children: React.ReactNode }) {
  return (
    <div className="mx-auto max-w-3xl px-6 py-12">
      <h1 className="text-3xl font-bold">Referrals</h1>
      <div className="mt-6">{children}</div>
    </div>
  )
}

function Count({ label, value }: { label: string; value: number }) {
  return (
    <div className="rounded-xl border border-slate-200 p-4">
      <dt className="text-sm text-slate-600">{label}</dt>
      <dd className="mt-1 text-2xl font-bold">{value}</dd>
    </div>
  )
}

function Total({ label, cents }: { label: string; cents: number }) {
  return (
    <div>
      <dt className="text-slate-500">{label}</dt>
      <dd className="font-semibold">{money(cents)}</dd>
    </div>
  )
}
