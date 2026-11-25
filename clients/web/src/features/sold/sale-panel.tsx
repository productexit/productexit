import { useState, type FormEvent } from 'react'
import { ApiError } from '../../lib/api'
import type { Deal } from '../deals/schemas'
import { useSetCaseStudyConsent, useSetSaleVisibility } from './api'
import { saleVisibilitySchema, type SaleVisibility } from './schemas'

const choices: { value: SaleVisibility; label: string; detail: string }[] = [
  { value: 'anonymous', label: 'Anonymous', detail: 'Category, price range and multiple only. Recommended.' },
  { value: 'full', label: 'Full', detail: 'The business name and the exact price.' },
  { value: 'hidden', label: 'Hidden', detail: 'Leave this sale off the public record.' },
]

const labelFor = (v: SaleVisibility) => choices.find((c) => c.value === v)?.label ?? v

/** The completed deal's public-record choices: how the sale shows on /sold, and a success story. */
export function SoldPanel({ deal }: { deal: Deal }) {
  if (deal.status !== 'completed') return null
  return (
    <section aria-labelledby="sold-heading" className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 id="sold-heading" className="font-display text-2xl">Recently sold</h2>
      <SaleVisibilityChoice deal={deal} />
      <StoryConsent deal={deal} />
    </section>
  )
}

function SaleVisibilityChoice({ deal }: { deal: Deal }) {
  const seller = deal.viewerRole === 'seller'
  const mutation = useSetSaleVisibility(deal.id)
  const [editing, setEditing] = useState(!deal.saleVisibilityAnswered)
  const [choice, setChoice] = useState<SaleVisibility>(deal.saleVisibility)
  const error = mutation.error instanceof ApiError ? mutation.error.message : mutation.error ? 'The choice could not be saved.' : null

  if (!seller) {
    return (
      <div className="mt-4">
        <p className="text-slate-700">
          {deal.saleVisibilityAnswered
            ? <>The seller has chosen to show this sale as <strong>{labelFor(deal.saleVisibility)}</strong> on the public Recently sold page.</>
            : 'The seller decides whether this sale appears on the public Recently sold page. Until they choose, it shows anonymously.'}
        </p>
      </div>
    )
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const parsed = saleVisibilitySchema.parse(choice)
    mutation.mutate(parsed, { onSuccess: () => setEditing(false) })
  }

  if (!editing) {
    return (
      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <p className="text-slate-700">
          This sale is shown as <strong>{labelFor(deal.saleVisibility)}</strong> on Recently sold.
        </p>
        <button type="button" onClick={() => setEditing(true)} className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">
          Change
        </button>
      </div>
    )
  }

  return (
    <form onSubmit={submit} className="mt-4 space-y-4">
      <fieldset>
        <legend className="font-semibold text-ink">Show this sale publicly?</legend>
        <p className="mt-1 text-sm text-slate-600">Recently sold shows what software businesses sold for and how they compare.</p>
        <div className="mt-3 space-y-2">
          {choices.map((c) => {
            const disabled = c.value === 'full' && deal.saleIdentityConfidential
            return (
              <div key={c.value} className={`flex gap-3 rounded-xl border p-4 ${disabled ? 'opacity-60' : 'hover:bg-slate-50'} ${choice === c.value ? 'border-brand-600' : 'border-slate-200'}`}>
                <input
                  id={`sale-visibility-${c.value}`}
                  type="radio"
                  name="sale-visibility"
                  value={c.value}
                  checked={choice === c.value}
                  disabled={disabled}
                  onChange={() => setChoice(c.value)}
                  className="mt-1"
                />
                <label htmlFor={`sale-visibility-${c.value}`} className={disabled ? '' : 'cursor-pointer'}>
                  <span className="block font-semibold text-ink">{c.label}</span>
                  <span className="block text-sm text-slate-600">{c.detail}</span>
                </label>
              </div>
            )
          })}
        </div>
        {deal.saleIdentityConfidential && (
          <p className="mt-2 text-sm text-slate-600">An NDA keeps this business's name confidential, so the sale can only be anonymous or hidden.</p>
        )}
      </fieldset>
      {error && <p role="alert" className="text-sm text-red-700">{error}</p>}
      <div className="flex gap-3">
        <button type="submit" disabled={mutation.isPending} className="rounded-lg bg-ink px-5 py-2.5 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
          {mutation.isPending ? 'Saving…' : 'Save choice'}
        </button>
        {deal.saleVisibilityAnswered && (
          <button type="button" onClick={() => { setChoice(deal.saleVisibility); setEditing(false) }} className="rounded-lg border border-slate-300 px-5 py-2.5 font-semibold hover:bg-slate-50">
            Cancel
          </button>
        )}
      </div>
    </form>
  )
}

function StoryConsent({ deal }: { deal: Deal }) {
  const mutation = useSetCaseStudyConsent(deal.id)
  const other = deal.viewerRole === 'seller' ? deal.buyer.displayName : deal.seller.displayName
  const error = mutation.error instanceof ApiError ? mutation.error.message : mutation.error ? 'Your answer could not be saved.' : null
  const { mine, theirs } = deal.caseStudyConsent

  return (
    <div className="mt-8 border-t border-slate-200 pt-6">
      <h3 className="font-semibold text-ink">A success story</h3>
      <p className="mt-1 text-sm text-slate-600">
        Product Exit may publish a short write-up of this sale, with a quote from each of you. Both of you must agree first, and
        either of you can withdraw. Withdrawing takes a published story down.
      </p>
      <label className="mt-4 flex items-start gap-3">
        <input
          type="checkbox"
          checked={mine}
          disabled={mutation.isPending}
          onChange={(e) => mutation.mutate(e.target.checked)}
          className="mt-1"
        />
        <span>I agree to a success story about this deal.</span>
      </label>
      <p className="mt-2 text-sm text-slate-600">
        {theirs ? `${other} has agreed.` : `${other} has not agreed yet.`}
        {mine && theirs && ' Product Exit can now write it up.'}
      </p>
      {error && <p role="alert" className="mt-2 text-sm text-red-700">{error}</p>}
    </div>
  )
}
