import { useId, useState, type FormEvent } from 'react'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import { amountHint, centsToText, money, moneyTextToCents } from '../../lib/format'
import type { AssetType } from '../marketplace/schemas'
import { usePublicSettings } from '../platform/api'
import type { CounterInput } from './api'

type Mutation = { mutate: (input: CounterInput, opts: { onSuccess: () => void }) => void; isPending: boolean; error: Error | null }

function optionalInt(text: string): number | null {
  const t = text.trim()
  if (t === '') return null
  const n = Number(t)
  return Number.isInteger(n) ? n : Number.NaN
}

/**
 * A counter-offer: a price, optionally the inspection period and post-sale
 * support, a note, and how long it stays open. Used by the seller (on a buyer's
 * offer or an ended auction's high bid) and by the buyer countering back.
 */
export function CounterDialog({
  title,
  currency,
  currentCents,
  counter,
  assetType,
  onClose,
}: {
  title: string
  currency: string
  /** The amount on the table: the field starts here. */
  currentCents: number
  counter: Mutation
  /** A channel's inspection has to outlast YouTube's wait for new owners. */
  assetType?: AssetType
  onClose: () => void
}) {
  const channel = assetType === 'social_channel'
  const platformMin = usePublicSettings().data?.minInspectionDays ?? 7
  const minInspectionDays = channel ? Math.max(14, platformMin) : platformMin
  const noteId = useId()
  const [amount, setAmount] = useState(() => centsToText(currentCents))
  const [inspection, setInspection] = useState('')
  const [support, setSupport] = useState('')
  const [message, setMessage] = useState('')
  const [termsNote, setTermsNote] = useState('')
  const [expires, setExpires] = useState('7')

  const cents = moneyTextToCents(amount)
  const inspectionDays = optionalInt(inspection)
  const supportDays = optionalInt(support)
  const expiresInDays = optionalInt(expires)
  const invalid =
    cents === null || cents < 100 ||
    Number.isNaN(inspectionDays) || (inspectionDays !== null && (inspectionDays < minInspectionDays || inspectionDays > 30)) ||
    Number.isNaN(supportDays) || (supportDays !== null && (supportDays < 0 || supportDays > 365)) ||
    expiresInDays === null || Number.isNaN(expiresInDays) || expiresInDays < 1 || expiresInDays > 30

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (invalid || cents === null) return
    counter.mutate(
      { amountCents: cents, inspectionDays, supportDays, message: message.trim(), termsNote: termsNote.trim(), expiresInDays },
      { onSuccess: onClose },
    )
  }

  const input = 'mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'
  return (
    <Dialog title={title} onClose={onClose}>
      <form onSubmit={onSubmit} className="space-y-4">
        <label className="block text-sm font-medium text-slate-700">
          Your price ({currency})
          <input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" required autoComplete="off" className={`${input} font-mono`} />
        </label>
        {amount.trim() !== '' && cents === null && <p role="alert" className="text-sm text-red-700">{amountHint}</p>}
        <p className="text-sm text-slate-500">Currently {money(currentCents, currency)}.</p>
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block text-sm font-medium text-slate-700">
            Inspection period, days (optional)
            <input value={inspection} onChange={(e) => setInspection(e.target.value)} inputMode="numeric" placeholder={`${minInspectionDays}–30`} aria-describedby={channel ? noteId : undefined} className={input} />
          </label>
          <label className="block text-sm font-medium text-slate-700">
            Post-sale support, days (optional)
            <input value={support} onChange={(e) => setSupport(e.target.value)} inputMode="numeric" placeholder="0–365" className={input} />
          </label>
        </div>
        {channel && (
          <p id={noteId} className="text-sm text-slate-600">
            A channel’s inspection is at least {minInspectionDays} days, because YouTube makes a new owner wait 7 days before they can become the primary owner.
          </p>
        )}
        <label className="block text-sm font-medium text-slate-700">
          Message (optional)
          <textarea value={message} onChange={(e) => setMessage(e.target.value)} rows={3} maxLength={2000} className={input} />
        </label>
        <label className="block text-sm font-medium text-slate-700">
          Terms (optional)
          <textarea value={termsNote} onChange={(e) => setTermsNote(e.target.value)} rows={2} maxLength={2000} placeholder="Anything else this price includes" className={input} />
        </label>
        <label className="block text-sm font-medium text-slate-700">
          Open for (days)
          <input value={expires} onChange={(e) => setExpires(e.target.value)} inputMode="numeric" className={`${input} max-w-32`} />
        </label>
        <p className="text-sm text-slate-500">Leave a term blank to keep the listing's own. The other side can accept, decline or counter back. It lapses if nobody answers in time.</p>
        <FormError error={counter.error} />
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
          <button type="submit" disabled={counter.isPending || invalid} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
            {counter.isPending ? 'Sending…' : 'Send counter-offer'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
