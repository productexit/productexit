import { useState, type FormEvent } from 'react'
import { FormError, SubmitButton } from '../components/form'
import {
  downloadTaxForm,
  type AdminReward,
  useFlaggedReferrals,
  usePayReward,
  useReferralAction,
  useRewardsForPayout,
} from '../features/account/api'
import { longDate, money } from '../lib/format'

const flagLabels: Record<string, string> = {
  same_email_domain: 'Same company email domain',
  same_ip_24h: 'Same network as the referrer, within a day',
  same_device: 'Same browser as the referrer',
}

/** Admin → Referrals: flagged referrals to clear or void, and the payout queue. */
export function AdminReferralsPage() {
  return (
    <div className="space-y-12">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">Referrals</h2>
        <p className="mt-1 text-sm text-slate-600">Check flagged referrals before they earn anything. Pay approved rewards with the bank or PayPal reference.</p>
      </header>
      <FlaggedSection />
      <PayoutSection />
    </div>
  )
}

function FlaggedSection() {
  const flagged = useFlaggedReferrals()
  const act = useReferralAction()
  if (flagged.isPending) return <p className="text-slate-600">Loading…</p>
  if (flagged.error) return <FormError error={flagged.error} />
  const items = flagged.data.items
  return (
    <section aria-labelledby="flagged-heading" className="space-y-4">
      <h3 id="flagged-heading" className="text-lg font-bold">Flagged</h3>
      {items.length === 0 && <p className="text-sm text-slate-600">Nothing waiting.</p>}
      <ul className="space-y-3">
        {items.map((r) => (
          <li key={r.id} className="rounded-xl border border-slate-200 p-4">
            <p className="font-semibold">
              {r.referredName} <span className="font-normal text-slate-500">referred by {r.referrerName}</span>
            </p>
            <p className="text-sm text-slate-600">{r.referredEmail}</p>
            <ul className="mt-2 list-disc pl-5 text-sm text-amber-900">
              {r.flags.map((f) => (
                <li key={f}>{flagLabels[f] ?? f}</li>
              ))}
            </ul>
            <div className="mt-3 flex gap-3 text-sm">
              <button type="button" onClick={() => act.mutate({ id: r.id, action: 'clear' })} className="rounded-lg bg-ink px-3 py-1.5 font-semibold text-white hover:bg-ink-soft">
                It's genuine: clear
              </button>
              <button type="button" onClick={() => act.mutate({ id: r.id, action: 'void' })} className="rounded-lg border border-red-300 px-3 py-1.5 font-semibold text-red-800 hover:bg-red-50">
                Void
              </button>
            </div>
          </li>
        ))}
      </ul>
      <FormError error={act.error} />
    </section>
  )
}

function PayoutSection() {
  const approved = useRewardsForPayout('approved')
  if (approved.isPending) return <p className="text-slate-600">Loading…</p>
  if (approved.error) return <FormError error={approved.error} />
  const items = approved.data.items
  return (
    <section aria-labelledby="payout-heading" className="space-y-4">
      <h3 id="payout-heading" className="text-lg font-bold">Ready to pay</h3>
      {items.length === 0 && <p className="text-sm text-slate-600">No approved rewards waiting.</p>}
      <ul className="space-y-3">
        {items.map((r) => (
          <PayRow key={r.id} reward={r} />
        ))}
      </ul>
    </section>
  )
}

function PayRow({ reward }: { reward: AdminReward }) {
  const pay = usePayReward()
  const [downloadError, setDownloadError] = useState<Error | null>(null)

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const reference = String(new FormData(e.currentTarget).get('reference'))
    pay.mutate({ id: reward.id, reference })
  }

  async function openW9() {
    setDownloadError(null)
    try {
      const blob = await downloadTaxForm(reward.referrerId)
      const url = URL.createObjectURL(blob)
      window.open(url, '_blank', 'noopener')
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000)
    } catch (err) {
      setDownloadError(err as Error)
    }
  }

  return (
    <li className="rounded-xl border border-slate-200 p-4">
      <p className="font-semibold">
        {money(reward.amountCents, reward.currency)} to {reward.referrerName}{' '}
        <span className="font-normal text-slate-500">for SLB-{reward.dealNumber}</span>
      </p>
      <p className="mt-1 text-sm text-slate-600">
        Sale price {money(reward.salePriceCents, reward.currency)}. Success fee received {money(reward.collectedFeeCents, reward.currency)}.
        {reward.sellerNoteCents > 0 && <> {money(reward.sellerNoteCents, reward.currency)} of the price is paid later on a seller note.</>}
      </p>
      <form onSubmit={onSubmit} className="mt-3 flex flex-wrap items-end gap-3">
        <label className="block text-sm font-medium text-slate-700">
          Payment reference
          <input name="reference" required maxLength={200} className="mt-1 block rounded-md border border-slate-300 px-3 py-2" />
        </label>
        <SubmitButton pending={pay.isPending}>Mark paid</SubmitButton>
        <button type="button" onClick={openW9} className="text-sm font-medium text-brand-700">
          View W-9
        </button>
      </form>
      <FormError error={pay.error} />
      <FormError error={downloadError} />
      {pay.isSuccess && <p role="status" className="mt-2 text-sm text-green-800">Recorded. {longDate(new Date().toISOString())}</p>}
    </li>
  )
}
