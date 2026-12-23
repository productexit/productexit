import { useState, type ChangeEvent } from 'react'
import { FormError } from '../components/form'
import { useReferralSummary, useUploadTaxForm, type ReferralTerms, type Reward } from '../features/account/api'
import { ApiError } from '../lib/api'
import { copyText } from '../lib/clipboard'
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
  const [copied, setCopied] = useState<boolean | null>(null)

  if (summary.isPending) return <Shell><p className="text-slate-600">Loading…</p></Shell>
  if (summary.error) return <Shell><FormError error={summary.error} /></Shell>
  const s = summary.data

  // Rewards are paid in the deal's currency, and different currencies don't add up.
  const totals = s.totals.length > 0 ? s.totals : [{ currency: 'USD', pendingCents: s.pendingCents, approvedCents: s.approvedCents, paidCents: s.paidCents }]

  async function copy() {
    setCopied(await copyText(s.link))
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
          Share it with sellers you know.{' '}
          {s.terms.rewardBps > 0
            ? <>When a seller you referred completes a sale, you earn <strong>{sharePercent(s.terms.rewardBps)} of the success fee</strong> Product Exit charges on it.</>
            : 'No referral rewards are offered at the moment.'}{' '}
          It counts when they create their account after opening your link, in the same browser tab.
        </p>
        <div className="flex flex-wrap items-center gap-3">
          <code className="break-all rounded-lg bg-slate-100 px-3 py-2 text-sm">{s.link}</code>
          <button type="button" onClick={() => void copy()} className="rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold hover:bg-slate-50">
            {copied ? 'Copied' : 'Copy link'}
          </button>
        </div>
        {copied === false && <p role="alert" className="text-sm text-red-700">We couldn’t copy the link. Select it and copy it yourself.</p>}
      </section>

      {s.terms.rewardBps > 0 && <Commission terms={s.terms} />}

      <dl className="mt-8 grid grid-cols-3 gap-4 text-center">
        <Count label="Signups" value={s.signups} />
        <Count label="Listings" value={s.listingsReferred} />
        <Count label="Closed deals" value={s.closedDeals} />
      </dl>

      <section aria-labelledby="rewards-heading" className="mt-10 space-y-4">
        <h2 id="rewards-heading" className="text-xl font-bold">Rewards</h2>
        {totals.map((t) => (
          <dl key={t.currency} aria-label={`Rewards in ${t.currency}`} className="grid grid-cols-3 gap-4 text-sm">
            <Total label="Held" cents={t.pendingCents} currency={t.currency} />
            <Total label="Approved" cents={t.approvedCents} currency={t.currency} />
            <Total label="Paid" cents={t.paidCents} currency={t.currency} />
          </dl>
        ))}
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

/** Display only: a share of a percentage, to two decimals ("20%", "0.3%"). */
function sharePercent(bps: number): string {
  return new Intl.NumberFormat('en-US', { style: 'percent', maximumFractionDigits: 2 }).format(bps / 10_000)
}

/** Seller's fee, our part and the referrer's part, as a share of the sale price. */
function Commission({ terms }: { terms: ReferralTerms }) {
  const single = terms.rates.length === 1
  const example = money(terms.exampleSaleCents)
  function rowLabel(plan: ReferralTerms['rates'][number]['plan']): string {
    switch (plan) {
      case 'basic':
        return single ? 'Every listing' : 'Standard rate'
      case 'plus':
        return 'Plus plan'
      case 'premium':
        return 'Premium plan'
      default: {
        const never: never = plan
        return never
      }
    }
  }
  return (
    <section aria-labelledby="commission-heading" className="mt-8 space-y-3">
      <h2 id="commission-heading" className="text-xl font-bold">What you earn</h2>
      <p className="text-sm text-slate-600">
        The seller pays a success fee when the sale completes. You get {sharePercent(terms.rewardBps)} of that fee and Product Exit keeps{' '}
        {sharePercent(10_000 - terms.rewardBps)}. Your reward comes out of our part: the seller pays the same fee with or without a referral.
      </p>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <caption className="sr-only">Success fee split, as a share of the sale price and on a {example} sale</caption>
          <thead className="text-left text-slate-500">
            <tr>
              <th scope="col" className="py-2 pr-4 font-medium">Listing</th>
              <th scope="col" className="py-2 pr-4 font-medium">Seller pays</th>
              <th scope="col" className="py-2 pr-4 font-medium">Product Exit keeps</th>
              <th scope="col" className="py-2 font-medium">You earn</th>
            </tr>
          </thead>
          <tbody>
            {terms.rates.map((r) => {
              const rewardBps = (r.feeBps * terms.rewardBps) / 10_000
              return (
                <tr key={r.plan} className="border-t border-slate-200 align-top">
                  <th scope="row" className="py-2 pr-4 text-left font-medium">{rowLabel(r.plan)}</th>
                  <td className="py-2 pr-4">
                    {sharePercent(r.feeBps)} of the sale
                    <span className="block text-slate-500">{money(r.exampleFeeCents)} on {example}</span>
                  </td>
                  <td className="py-2 pr-4">
                    {sharePercent(r.feeBps - rewardBps)} of the sale
                    <span className="block text-slate-500">{money(r.exampleKeptCents)} on {example}</span>
                  </td>
                  <td className="py-2 font-semibold text-slate-900">
                    {sharePercent(rewardBps)} of the sale
                    <span className="block font-normal text-slate-500">{money(r.exampleRewardCents)} on {example}</span>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      <ul className="list-disc space-y-1 pl-5 text-sm text-slate-600">
        <li>Your share is always {sharePercent(terms.rewardBps)} of the fee actually charged on the deal, which is fixed when the deal opens.</li>
        <li>It is earned when the deal completes and the seller&apos;s identity is verified. We hold some referrals for review, for example when the two accounts appear connected.</li>
        <li>Each reward is held for {terms.holdDays} {terms.holdDays === 1 ? 'day' : 'days'} before payout and is cancelled if the deal is refunded.</li>
      </ul>
    </section>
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

function Total({ label, cents, currency }: { label: string; cents: number; currency: string }) {
  return (
    <div>
      <dt className="text-slate-500">{label}</dt>
      <dd className="font-semibold">{money(cents, currency)}</dd>
    </div>
  )
}
