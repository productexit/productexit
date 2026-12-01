import { useId, useState } from 'react'
import { moneyTextToCents } from '../../lib/format'
import { formatMoney } from '../../lib/money'
import { useLowerPrice } from './api'

/**
 * Checks a typed price against the current asking price. Returns the new price
 * in cents, or an error message. Whole-currency text with optional cents.
 */
export function validateLowerPrice(
  text: string,
  currentCents: number,
  currency: string,
): { cents: number; error?: undefined } | { cents?: undefined; error: string } {
  const cents = moneyTextToCents(text)
  if (cents === null || cents <= 0) return { error: 'Enter a price, for example 9,500 or 9,500.50.' }
  if (cents >= currentCents) {
    return { error: `The new price must be lower than the current ${formatMoney(currentCents, currency)}. Prices can only go down.` }
  }
  return { cents }
}

/** Asking price of a live fixed-price listing, with a "Lower price" action. */
export function LowerPriceCard({ productId, askingPriceCents, currency }: { productId: string; askingPriceCents: number; currency: string }) {
  const id = useId()
  const [open, setOpen] = useState(false)
  const [text, setText] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState<string | null>(null)
  const lower = useLowerPrice(productId)

  const submit = () => {
    const v = validateLowerPrice(text, askingPriceCents, currency)
    if (v.error !== undefined) {
      setError(v.error)
      return
    }
    setError(null)
    lower.mutate({ askingPriceCents: v.cents, currency }, {
      onSuccess: () => {
        setDone(`Price lowered to ${formatMoney(v.cents, currency)}. People watching this listing will be told.`)
        setOpen(false)
        setText('')
      },
    })
  }

  return (
    <div className="mt-5 rounded-xl bg-slate-50 p-5" data-testid="lower-price">
      <p className="text-sm text-slate-500">Asking price</p>
      <p className="font-mono text-2xl">{formatMoney(askingPriceCents, currency)}</p>
      {done && <p role="status" className="mt-2 text-sm text-green-800">{done}</p>}
      {!open ? (
        <button type="button" onClick={() => { setOpen(true); setDone(null) }}
          className="mt-3 rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-white">
          Lower price
        </button>
      ) : (
        <div className="mt-3 max-w-sm">
          <label htmlFor={id} className="text-sm font-medium">New asking price ({currency})</label>
          <input id={id} inputMode="decimal" autoComplete="off" value={text}
            onChange={(e) => { setText(e.target.value); setError(null) }}
            onKeyDown={(e) => { if (e.key === 'Enter') submit() }}
            aria-invalid={error !== null} aria-describedby={`${id}-help`}
            className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5 font-mono focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none" />
          <p id={`${id}-help`} className="mt-1 text-sm text-slate-500">
            You can only lower the price of a live listing, never raise it. Watchers are notified.
          </p>
          {(error ?? lower.error?.message) && <p role="alert" className="mt-2 text-sm text-red-700">{error ?? lower.error?.message}</p>}
          <div className="mt-3 flex gap-3">
            <button type="button" disabled={lower.isPending} onClick={submit}
              className="rounded-lg bg-brand-600 px-4 py-2 font-semibold text-white hover:bg-brand-700 disabled:opacity-60">
              {lower.isPending ? 'Saving…' : 'Confirm new price'}
            </button>
            <button type="button" onClick={() => { setOpen(false); setError(null); lower.reset() }}
              className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-white">
              Cancel
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
